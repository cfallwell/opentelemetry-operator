// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package instrumentation

import (
	"errors"
	"fmt"

	corev1 "k8s.io/api/core/v1"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
)

const (
	// Modern .NET (Core) profiler env vars — honored by .NET 6/7/8/9/10.
	envDotNetCoreClrEnableProfiling = "CORECLR_ENABLE_PROFILING"
	envDotNetCoreClrProfiler        = "CORECLR_PROFILER"
	envDotNetCoreClrProfilerPath    = "CORECLR_PROFILER_PATH"
	// Legacy CLR profiler env vars — required by .NET Framework 4.x on Windows.
	// The operator sets both COR_* and CORECLR_* on Windows pods because a
	// given container may host either runtime and we cannot detect which
	// from the mutating webhook.
	envDotNetCorEnableProfiling = "COR_ENABLE_PROFILING"
	envDotNetCorProfiler        = "COR_PROFILER"
	envDotNetCorProfilerPath    = "COR_PROFILER_PATH"

	envDotNetAdditionalDeps             = "DOTNET_ADDITIONAL_DEPS"
	envDotNetSharedStore                = "DOTNET_SHARED_STORE"
	envDotNetStartupHook                = "DOTNET_STARTUP_HOOKS"
	envDotNetOTelAutoHome               = "OTEL_DOTNET_AUTO_HOME"
	dotNetCoreClrEnableProfilingEnabled = "1"
	dotNetCoreClrProfilerID             = "{918728DD-259F-4A6A-AC2B-B85E1B658318}"

	// Linux payload paths.
	dotNetCoreClrProfilerGlibcPath = "/otel-auto-instrumentation-dotnet/linux/OpenTelemetry.AutoInstrumentation.Native.so"
	dotNetCoreClrProfilerMuslPath  = "/otel-auto-instrumentation-dotnet/linux-musl/OpenTelemetry.AutoInstrumentation.Native.so"
	dotNetAdditionalDepsPath       = "/otel-auto-instrumentation-dotnet/AdditionalDeps"
	dotNetOTelAutoHomePath         = "/otel-auto-instrumentation-dotnet"
	dotNetSharedStorePath          = "/otel-auto-instrumentation-dotnet/store"
	dotNetStartupHookPath          = "/otel-auto-instrumentation-dotnet/net/OpenTelemetry.AutoInstrumentation.StartupHook.dll"

	// Windows payload paths. The Windows init container ships the payload
	// under C:\autoinstrumentation and copies it to C:\otel-auto-instrumentation-dotnet
	// on the shared emptyDir volume. Backslashes must be escaped in Go
	// string literals.
	dotNetCoreClrProfilerWinPath = `C:\otel-auto-instrumentation-dotnet\win-x64\OpenTelemetry.AutoInstrumentation.Native.dll`
	dotNetAdditionalDepsWinPath  = `C:\otel-auto-instrumentation-dotnet\AdditionalDeps`
	dotNetOTelAutoHomeWinPath    = `C:\otel-auto-instrumentation-dotnet`
	dotNetSharedStoreWinPath     = `C:\otel-auto-instrumentation-dotnet\store`
	dotNetStartupHookWinPath     = `C:\otel-auto-instrumentation-dotnet\net\OpenTelemetry.AutoInstrumentation.StartupHook.dll`

	dotnetVolumeName        = volumeName + "-dotnet"
	dotnetInitContainerName = initContainerName + "-dotnet"
	dotnetInstrMountPath    = "/otel-auto-instrumentation-dotnet"
	dotnetInstrMountPathWin = `C:\otel-auto-instrumentation-dotnet`

	// Kubernetes well-known label used to detect Windows pods.
	labelKubernetesOS = "kubernetes.io/os"
	osWindows         = "windows"
)

// Supported .NET runtime identifiers (https://learn.microsoft.com/en-us/dotnet/core/rid-catalog),
// can be set by instrumentation.opentelemetry.io/otel-dotnet-auto-runtime.
const (
	dotNetRuntimeLinuxGlibc = "linux-x64"
	dotNetRuntimeLinuxMusl  = "linux-musl-x64"
	dotNetRuntimeWindows    = "win-x64"
)

func injectDotNetSDKToContainer(dotNetSpec v1alpha1.DotNet, container *corev1.Container, runtime string) error {
	volume := instrVolume(dotNetSpec.VolumeClaimTemplate, dotnetVolumeName, dotNetSpec.VolumeSizeLimit)

	err := validateContainerEnv(container.Env, envDotNetStartupHook, envDotNetAdditionalDeps, envDotNetSharedStore)
	if err != nil {
		return err
	}

	// check if OTEL_DOTNET_AUTO_HOME env var is already set in the container
	// if it is already set, then we assume that .NET Auto-instrumentation is already configured for this container
	if getIndexOfEnv(container.Env, envDotNetOTelAutoHome) > -1 {
		return errors.New("OTEL_DOTNET_AUTO_HOME environment variable is already set in the container")
	}

	// check if OTEL_DOTNET_AUTO_HOME env var is already set in the .NET instrumentation spec
	// if it is already set, then we assume that .NET Auto-instrumentation is already configured for this container
	if getIndexOfEnv(dotNetSpec.Env, envDotNetOTelAutoHome) > -1 {
		return errors.New("OTEL_DOTNET_AUTO_HOME environment variable is already set in the .NET instrumentation spec")
	}
	if runtime != "" && runtime != dotNetRuntimeLinuxGlibc && runtime != dotNetRuntimeLinuxMusl && runtime != dotNetRuntimeWindows {
		return fmt.Errorf("provided instrumentation.opentelemetry.io/otel-dotnet-auto-runtime annotation value '%s' is not supported", runtime)
	}

	// inject .NET instrumentation spec env vars.
	container.Env = appendIfNotSet(container.Env, dotNetSpec.Env...)

	mountPath := dotnetInstrMountPath
	if runtime == dotNetRuntimeWindows {
		mountPath = dotnetInstrMountPathWin
	}
	container.VolumeMounts = append(container.VolumeMounts, corev1.VolumeMount{
		Name:      volume.Name,
		MountPath: mountPath,
	})
	return nil
}

func injectDotNetSDKToPod(dotNetSpec v1alpha1.DotNet, pod corev1.Pod, firstContainerName string, instSpec v1alpha1.InstrumentationSpec, runtime string) corev1.Pod {
	volume := instrVolume(dotNetSpec.VolumeClaimTemplate, dotnetVolumeName, dotNetSpec.VolumeSizeLimit)

	// We just inject Volumes and init containers for the first processed container.
	if isInitContainerMissing(pod, dotnetInitContainerName) {
		pod.Spec.Volumes = append(pod.Spec.Volumes, volume)

		var (
			command   []string
			mountPath = dotnetInstrMountPath
		)
		if runtime == dotNetRuntimeWindows {
			// Windows containers do not have `cp`. Use xcopy, which is
			// available in both nanoserver and servercore base images.
			// /E copies subdirectories including empty; /I assumes
			// destination is a directory; /Y suppresses overwrite prompts;
			// /Q avoids listing every file to the log.
			command = []string{
				"cmd", "/S", "/C",
				`xcopy /E /I /Y /Q C:\autoinstrumentation\* C:\otel-auto-instrumentation-dotnet\`,
			}
			mountPath = dotnetInstrMountPathWin
		} else {
			command = []string{"cp", "-r", "/autoinstrumentation/.", dotnetInstrMountPath}
		}

		initContainer := corev1.Container{
			Name:      dotnetInitContainerName,
			Image:     dotNetSpec.Image,
			Command:   command,
			Resources: dotNetSpec.Resources,
			VolumeMounts: []corev1.VolumeMount{{
				Name:      volume.Name,
				MountPath: mountPath,
			}},
			ImagePullPolicy: instSpec.ImagePullPolicy,
		}

		pod.Spec.InitContainers = insertInitContainer(&pod, initContainer, firstContainerName)
	}
	return pod
}

// injectDotNetSDK injects .NET instrumentation into the specified containers.
// Containers must point into the provided pod and be ordered with init containers first.
func injectDotNetSDK(dotNetSpec v1alpha1.DotNet, pod *corev1.Pod, containers []*corev1.Container, runtime string, instSpec v1alpha1.InstrumentationSpec) error {
	for _, container := range containers {
		if err := injectDotNetSDKToContainer(dotNetSpec, container, runtime); err != nil {
			return err
		}
	}
	if len(containers) > 0 {
		*pod = injectDotNetSDKToPod(dotNetSpec, *pod, containers[0].Name, instSpec, runtime)
	}
	return nil
}

func injectDefaultDotNetEnvVars(container *corev1.Container, runtime string) {
	if runtime == dotNetRuntimeWindows {
		injectDefaultDotNetEnvVarsWindows(container)
		return
	}

	coreClrProfilerPath := ""
	switch runtime {
	case "", dotNetRuntimeLinuxGlibc:
		coreClrProfilerPath = dotNetCoreClrProfilerGlibcPath
	case dotNetRuntimeLinuxMusl:
		coreClrProfilerPath = dotNetCoreClrProfilerMuslPath
	}

	setDotNetEnvVar(container, envDotNetCoreClrEnableProfiling, dotNetCoreClrEnableProfilingEnabled, false)

	setDotNetEnvVar(container, envDotNetCoreClrProfiler, dotNetCoreClrProfilerID, false)

	setDotNetEnvVar(container, envDotNetCoreClrProfilerPath, coreClrProfilerPath, false)

	setDotNetEnvVar(container, envDotNetStartupHook, dotNetStartupHookPath, true)

	setDotNetEnvVar(container, envDotNetAdditionalDeps, dotNetAdditionalDepsPath, true)

	setDotNetEnvVar(container, envDotNetOTelAutoHome, dotNetOTelAutoHomePath, false)

	setDotNetEnvVar(container, envDotNetSharedStore, dotNetSharedStorePath, true)
}

// injectDefaultDotNetEnvVarsWindows sets both the modern CORECLR_* and the
// legacy COR_* profiler env-var pairs. The modern set is honored by .NET
// (Core) 6+, the legacy set is required for .NET Framework 4.x. Setting
// both lets a single injected env block cover any Windows .NET workload
// without the operator having to detect which runtime the container hosts.
// DOTNET_STARTUP_HOOKS / DOTNET_ADDITIONAL_DEPS / DOTNET_SHARED_STORE apply
// only to modern .NET; they are harmless on .NET Framework, which ignores
// them.
func injectDefaultDotNetEnvVarsWindows(container *corev1.Container) {
	// Modern .NET (Core).
	setDotNetEnvVar(container, envDotNetCoreClrEnableProfiling, dotNetCoreClrEnableProfilingEnabled, false)
	setDotNetEnvVar(container, envDotNetCoreClrProfiler, dotNetCoreClrProfilerID, false)
	setDotNetEnvVar(container, envDotNetCoreClrProfilerPath, dotNetCoreClrProfilerWinPath, false)

	// Legacy .NET Framework 4.x.
	setDotNetEnvVar(container, envDotNetCorEnableProfiling, dotNetCoreClrEnableProfilingEnabled, false)
	setDotNetEnvVar(container, envDotNetCorProfiler, dotNetCoreClrProfilerID, false)
	setDotNetEnvVar(container, envDotNetCorProfilerPath, dotNetCoreClrProfilerWinPath, false)

	// Shared.
	setDotNetEnvVar(container, envDotNetStartupHook, dotNetStartupHookWinPath, true)
	setDotNetEnvVar(container, envDotNetAdditionalDeps, dotNetAdditionalDepsWinPath, true)
	setDotNetEnvVar(container, envDotNetOTelAutoHome, dotNetOTelAutoHomeWinPath, false)
	setDotNetEnvVar(container, envDotNetSharedStore, dotNetSharedStoreWinPath, true)
}

// isWindowsPod reports whether the pod is targeted at Windows nodes based
// on the kubernetes.io/os nodeSelector or a matching nodeAffinity term.
// Used to auto-select the win-x64 runtime when the workload does not set
// the otel-dotnet-auto-runtime annotation explicitly.
func isWindowsPod(pod corev1.Pod) bool {
	if v, ok := pod.Spec.NodeSelector[labelKubernetesOS]; ok && v == osWindows {
		return true
	}
	if pod.Spec.Affinity != nil && pod.Spec.Affinity.NodeAffinity != nil &&
		pod.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution != nil {
		for _, term := range pod.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms {
			for _, expr := range term.MatchExpressions {
				if expr.Key == labelKubernetesOS && expr.Operator == corev1.NodeSelectorOpIn {
					for _, v := range expr.Values {
						if v == osWindows {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

// setDotNetEnvVar function sets env var to the container if not exist already.
// value of concatValues should be set to true if the env var supports multiple values separated by :.
// If it is set to false, the original container's env var value has priority.
func setDotNetEnvVar(container *corev1.Container, envVarName, envVarValue string, concatValues bool) {
	idx := getIndexOfEnv(container.Env, envVarName)
	if idx < 0 {
		container.Env = append(container.Env, corev1.EnvVar{
			Name:  envVarName,
			Value: envVarValue,
		})
		return
	}
	// Don't modify env var if it uses ValueFrom
	if container.Env[idx].ValueFrom != nil {
		return
	}
	if concatValues {
		container.Env[idx].Value = fmt.Sprintf("%s:%s", container.Env[idx].Value, envVarValue)
	}
}
