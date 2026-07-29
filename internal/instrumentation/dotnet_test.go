// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package instrumentation

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
)

func TestInjectDotNetSDK(t *testing.T) {
	tests := []struct {
		name string
		v1alpha1.DotNet
		pod      corev1.Pod
		runtime  string
		expected corev1.Pod
		err      error
	}{
		{
			name:   "CORECLR_ENABLE_PROFILING, CORECLR_PROFILER, CORECLR_PROFILER_PATH, DOTNET_STARTUP_HOOKS, DOTNET_SHARED_STORE, DOTNET_ADDITIONAL_DEPS, OTEL_DOTNET_AUTO_HOME not defined",
			DotNet: v1alpha1.DotNet{Image: "foo/bar:1", Env: []corev1.EnvVar{}, Resources: testResourceRequirements},
			pod: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{},
					},
				},
			},
			expected: corev1.Pod{
				Spec: corev1.PodSpec{
					Volumes: []corev1.Volume{
						{
							Name: "opentelemetry-auto-instrumentation-dotnet",
							VolumeSource: corev1.VolumeSource{
								EmptyDir: &corev1.EmptyDirVolumeSource{
									SizeLimit: &defaultVolumeLimitSize,
								},
							},
						},
					},
					InitContainers: []corev1.Container{
						{
							Name:    "opentelemetry-auto-instrumentation-dotnet",
							Image:   "foo/bar:1",
							Command: []string{"cp", "-r", "/autoinstrumentation/.", "/otel-auto-instrumentation-dotnet"},
							VolumeMounts: []corev1.VolumeMount{{
								Name:      "opentelemetry-auto-instrumentation-dotnet",
								MountPath: "/otel-auto-instrumentation-dotnet",
							}},
							Resources: testResourceRequirements,
						},
					},
					Containers: []corev1.Container{
						{
							VolumeMounts: []corev1.VolumeMount{
								{
									Name:      "opentelemetry-auto-instrumentation-dotnet",
									MountPath: "/otel-auto-instrumentation-dotnet",
								},
							},
							Env: []corev1.EnvVar{
								{
									Name:  envDotNetCoreClrEnableProfiling,
									Value: dotNetCoreClrEnableProfilingEnabled,
								},
								{
									Name:  envDotNetCoreClrProfiler,
									Value: dotNetCoreClrProfilerID,
								},
								{
									Name:  envDotNetCoreClrProfilerPath,
									Value: dotNetCoreClrProfilerGlibcPath,
								},
								{
									Name:  envDotNetStartupHook,
									Value: dotNetStartupHookPath,
								},
								{
									Name:  envDotNetAdditionalDeps,
									Value: dotNetAdditionalDepsPath,
								},
								{
									Name:  envDotNetOTelAutoHome,
									Value: dotNetOTelAutoHomePath,
								},
								{
									Name:  envDotNetSharedStore,
									Value: dotNetSharedStorePath,
								},
							},
						},
					},
				},
			},
			err: nil,
		},
		{
			name:   "CORECLR_ENABLE_PROFILING, CORECLR_PROFILER, CORECLR_PROFILER_PATH, DOTNET_STARTUP_HOOKS, DOTNET_ADDITIONAL_DEPS, DOTNET_SHARED_STORE defined",
			DotNet: v1alpha1.DotNet{Image: "foo/bar:1"},
			pod: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Env: []corev1.EnvVar{
								{
									Name:  envDotNetCoreClrEnableProfiling,
									Value: "/foo:/bar",
								},
								{
									Name:  envDotNetCoreClrProfiler,
									Value: "/foo:/bar",
								},
								{
									Name:  envDotNetCoreClrProfilerPath,
									Value: "/foo:/bar",
								},
								{
									Name:  envDotNetStartupHook,
									Value: "/foo:/bar",
								},
								{
									Name:  envDotNetAdditionalDeps,
									Value: "/foo:/bar",
								},
								{
									Name:  envDotNetSharedStore,
									Value: "/foo:/bar",
								},
							},
						},
					},
				},
			},
			expected: corev1.Pod{
				Spec: corev1.PodSpec{
					Volumes: []corev1.Volume{
						{
							Name: "opentelemetry-auto-instrumentation-dotnet",
							VolumeSource: corev1.VolumeSource{
								EmptyDir: &corev1.EmptyDirVolumeSource{
									SizeLimit: &defaultVolumeLimitSize,
								},
							},
						},
					},
					InitContainers: []corev1.Container{
						{
							Name:    "opentelemetry-auto-instrumentation-dotnet",
							Image:   "foo/bar:1",
							Command: []string{"cp", "-r", "/autoinstrumentation/.", "/otel-auto-instrumentation-dotnet"},
							VolumeMounts: []corev1.VolumeMount{{
								Name:      "opentelemetry-auto-instrumentation-dotnet",
								MountPath: "/otel-auto-instrumentation-dotnet",
							}},
						},
					},
					Containers: []corev1.Container{
						{
							VolumeMounts: []corev1.VolumeMount{
								{
									Name:      "opentelemetry-auto-instrumentation-dotnet",
									MountPath: "/otel-auto-instrumentation-dotnet",
								},
							},
							Env: []corev1.EnvVar{
								{
									Name:  envDotNetCoreClrEnableProfiling,
									Value: "/foo:/bar",
								},
								{
									Name:  envDotNetCoreClrProfiler,
									Value: "/foo:/bar",
								},
								{
									Name:  envDotNetCoreClrProfilerPath,
									Value: "/foo:/bar",
								},
								{
									Name:  envDotNetStartupHook,
									Value: fmt.Sprintf("%s:%s", "/foo:/bar", dotNetStartupHookPath),
								},
								{
									Name:  envDotNetAdditionalDeps,
									Value: fmt.Sprintf("%s:%s", "/foo:/bar", dotNetAdditionalDepsPath),
								},
								{
									Name:  envDotNetSharedStore,
									Value: fmt.Sprintf("%s:%s", "/foo:/bar", dotNetSharedStorePath),
								},
								{Name: envDotNetOTelAutoHome, Value: dotNetOTelAutoHomePath},
							},
						},
					},
				},
			},
			err: nil,
		},
		{
			name:   "DOTNET_STARTUP_HOOKS defined as ValueFrom",
			DotNet: v1alpha1.DotNet{Image: "foo/bar:1"},
			pod: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Env: []corev1.EnvVar{
								{
									Name:      envDotNetStartupHook,
									ValueFrom: &corev1.EnvVarSource{},
								},
							},
						},
					},
				},
			},
			expected: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Env: []corev1.EnvVar{
								{
									Name:      envDotNetStartupHook,
									ValueFrom: &corev1.EnvVarSource{},
								},
							},
						},
					},
				},
			},
			err: fmt.Errorf("the container defines env var value via ValueFrom, envVar: %s", envDotNetStartupHook),
		},
		{
			name:   "DOTNET_ADDITIONAL_DEPS defined as ValueFrom",
			DotNet: v1alpha1.DotNet{Image: "foo/bar:1"},
			pod: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Env: []corev1.EnvVar{
								{
									Name:      envDotNetAdditionalDeps,
									ValueFrom: &corev1.EnvVarSource{},
								},
							},
						},
					},
				},
			},
			expected: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Env: []corev1.EnvVar{
								{
									Name:      envDotNetAdditionalDeps,
									ValueFrom: &corev1.EnvVarSource{},
								},
							},
						},
					},
				},
			},
			err: fmt.Errorf("the container defines env var value via ValueFrom, envVar: %s", envDotNetAdditionalDeps),
		},
		{
			name:   "DOTNET_SHARED_STORE defined as ValueFrom",
			DotNet: v1alpha1.DotNet{Image: "foo/bar:1"},
			pod: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Env: []corev1.EnvVar{
								{
									Name:      envDotNetSharedStore,
									ValueFrom: &corev1.EnvVarSource{},
								},
							},
						},
					},
				},
			},
			expected: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Env: []corev1.EnvVar{
								{
									Name:      envDotNetSharedStore,
									ValueFrom: &corev1.EnvVarSource{},
								},
							},
						},
					},
				},
			},
			err: fmt.Errorf("the container defines env var value via ValueFrom, envVar: %s", envDotNetSharedStore),
		},
		{
			name:   "OTEL_DOTNET_AUTO_HOME already set in the container",
			DotNet: v1alpha1.DotNet{Image: "foo/bar:1"},
			pod: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Env: []corev1.EnvVar{
								{
									Name:  envDotNetOTelAutoHome,
									Value: "/otel-dotnet-auto",
								},
							},
						},
					},
				},
			},
			expected: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Env: []corev1.EnvVar{
								{
									Name:  envDotNetOTelAutoHome,
									Value: "/otel-dotnet-auto",
								},
							},
						},
					},
				},
			},
			err: errors.New("OTEL_DOTNET_AUTO_HOME environment variable is already set in the container"),
		},
		{
			name:   "OTEL_DOTNET_AUTO_HOME already set in the .NET instrumentation spec",
			DotNet: v1alpha1.DotNet{Image: "foo/bar:1", Env: []corev1.EnvVar{{Name: envDotNetOTelAutoHome, Value: dotNetOTelAutoHomePath}}},
			pod: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{},
					},
				},
			},
			expected: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{},
					},
				},
			},
			err: errors.New("OTEL_DOTNET_AUTO_HOME environment variable is already set in the .NET instrumentation spec"),
		},
		{
			name:   "runtime linux-x64",
			DotNet: v1alpha1.DotNet{Image: "foo/bar:1", Env: []corev1.EnvVar{}, Resources: testResourceRequirements},
			pod: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{},
					},
				},
			},
			runtime: dotNetRuntimeLinuxGlibc,
			expected: corev1.Pod{
				Spec: corev1.PodSpec{
					Volumes: []corev1.Volume{
						{
							Name: dotnetVolumeName,
							VolumeSource: corev1.VolumeSource{
								EmptyDir: &corev1.EmptyDirVolumeSource{
									SizeLimit: &defaultVolumeLimitSize,
								},
							},
						},
					},
					InitContainers: []corev1.Container{
						{
							Name:    dotnetInitContainerName,
							Image:   "foo/bar:1",
							Command: []string{"cp", "-r", "/autoinstrumentation/.", "/otel-auto-instrumentation-dotnet"},
							VolumeMounts: []corev1.VolumeMount{{
								Name:      dotnetVolumeName,
								MountPath: "/otel-auto-instrumentation-dotnet",
							}},
							Resources: testResourceRequirements,
						},
					},
					Containers: []corev1.Container{
						{
							VolumeMounts: []corev1.VolumeMount{
								{
									Name:      dotnetVolumeName,
									MountPath: "/otel-auto-instrumentation-dotnet",
								},
							},
							Env: []corev1.EnvVar{
								{
									Name:  envDotNetCoreClrEnableProfiling,
									Value: dotNetCoreClrEnableProfilingEnabled,
								},
								{
									Name:  envDotNetCoreClrProfiler,
									Value: dotNetCoreClrProfilerID,
								},
								{
									Name:  envDotNetCoreClrProfilerPath,
									Value: dotNetCoreClrProfilerGlibcPath,
								},
								{
									Name:  envDotNetStartupHook,
									Value: dotNetStartupHookPath,
								},
								{
									Name:  envDotNetAdditionalDeps,
									Value: dotNetAdditionalDepsPath,
								},
								{
									Name:  envDotNetOTelAutoHome,
									Value: dotNetOTelAutoHomePath,
								},
								{
									Name:  envDotNetSharedStore,
									Value: dotNetSharedStorePath,
								},
							},
						},
					},
				},
			},
			err: nil,
		},
		{
			name:   "runtime linux-musl-x64",
			DotNet: v1alpha1.DotNet{Image: "foo/bar:1", Env: []corev1.EnvVar{}, Resources: testResourceRequirements},
			pod: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{},
					},
				},
			},
			runtime: dotNetRuntimeLinuxMusl,
			expected: corev1.Pod{
				Spec: corev1.PodSpec{
					Volumes: []corev1.Volume{
						{
							Name: dotnetVolumeName,
							VolumeSource: corev1.VolumeSource{
								EmptyDir: &corev1.EmptyDirVolumeSource{
									SizeLimit: &defaultVolumeLimitSize,
								},
							},
						},
					},
					InitContainers: []corev1.Container{
						{
							Name:    dotnetInitContainerName,
							Image:   "foo/bar:1",
							Command: []string{"cp", "-r", "/autoinstrumentation/.", "/otel-auto-instrumentation-dotnet"},
							VolumeMounts: []corev1.VolumeMount{{
								Name:      dotnetVolumeName,
								MountPath: "/otel-auto-instrumentation-dotnet",
							}},
							Resources: testResourceRequirements,
						},
					},
					Containers: []corev1.Container{
						{
							VolumeMounts: []corev1.VolumeMount{
								{
									Name:      dotnetVolumeName,
									MountPath: "/otel-auto-instrumentation-dotnet",
								},
							},
							Env: []corev1.EnvVar{
								{
									Name:  envDotNetCoreClrEnableProfiling,
									Value: dotNetCoreClrEnableProfilingEnabled,
								},
								{
									Name:  envDotNetCoreClrProfiler,
									Value: dotNetCoreClrProfilerID,
								},
								{
									Name:  envDotNetCoreClrProfilerPath,
									Value: dotNetCoreClrProfilerMuslPath,
								},
								{
									Name:  envDotNetStartupHook,
									Value: dotNetStartupHookPath,
								},
								{
									Name:  envDotNetAdditionalDeps,
									Value: dotNetAdditionalDepsPath,
								},
								{
									Name:  envDotNetOTelAutoHome,
									Value: dotNetOTelAutoHomePath,
								},
								{
									Name:  envDotNetSharedStore,
									Value: dotNetSharedStorePath,
								},
							},
						},
					},
				},
			},
			err: nil,
		},
		{
			name:   "runtime not-supported",
			DotNet: v1alpha1.DotNet{Image: "foo/bar:1", Env: []corev1.EnvVar{}, Resources: testResourceRequirements},
			pod: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{},
					},
				},
				ObjectMeta: metav1.ObjectMeta{},
			},
			runtime: "not-supported",
			expected: corev1.Pod{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{},
					},
				},
			},
			err: errors.New("provided instrumentation.opentelemetry.io/otel-dotnet-auto-runtime annotation value 'not-supported' is not supported"),
		},
		{
			name:   "inject into init container",
			DotNet: v1alpha1.DotNet{Image: "foo/bar:1", Env: []corev1.EnvVar{}},
			pod: corev1.Pod{
				Spec: corev1.PodSpec{
					InitContainers: []corev1.Container{
						{
							Name: "my-init",
						},
					},
				},
			},
			runtime: "",
			expected: corev1.Pod{
				Spec: corev1.PodSpec{
					Volumes: []corev1.Volume{
						{
							Name: "opentelemetry-auto-instrumentation-dotnet",
							VolumeSource: corev1.VolumeSource{
								EmptyDir: &corev1.EmptyDirVolumeSource{
									SizeLimit: &defaultVolumeLimitSize,
								},
							},
						},
					},
					InitContainers: []corev1.Container{
						{
							Name:    "opentelemetry-auto-instrumentation-dotnet",
							Image:   "foo/bar:1",
							Command: []string{"cp", "-r", "/autoinstrumentation/.", "/otel-auto-instrumentation-dotnet"},
							VolumeMounts: []corev1.VolumeMount{{
								Name:      "opentelemetry-auto-instrumentation-dotnet",
								MountPath: "/otel-auto-instrumentation-dotnet",
							}},
						},
						{
							Name: "my-init",
							VolumeMounts: []corev1.VolumeMount{
								{
									Name:      "opentelemetry-auto-instrumentation-dotnet",
									MountPath: "/otel-auto-instrumentation-dotnet",
								},
							},
							Env: []corev1.EnvVar{
								{
									Name:  envDotNetCoreClrEnableProfiling,
									Value: dotNetCoreClrEnableProfilingEnabled,
								},
								{
									Name:  envDotNetCoreClrProfiler,
									Value: dotNetCoreClrProfilerID,
								},
								{
									Name:  envDotNetCoreClrProfilerPath,
									Value: dotNetCoreClrProfilerGlibcPath,
								},
								{
									Name:  envDotNetStartupHook,
									Value: dotNetStartupHookPath,
								},
								{
									Name:  envDotNetAdditionalDeps,
									Value: dotNetAdditionalDepsPath,
								},
								{
									Name:  envDotNetOTelAutoHome,
									Value: dotNetOTelAutoHomePath,
								},
								{
									Name:  envDotNetSharedStore,
									Value: dotNetSharedStorePath,
								},
							},
						},
					},
				},
			},
			err: nil,
		},
	}

	injector := sdkInjector{}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pod := test.pod

			// Collect all containers (regular first, then init)
			var containers []*corev1.Container
			for i := range pod.Spec.Containers {
				containers = append(containers, &pod.Spec.Containers[i])
			}
			for i := range pod.Spec.InitContainers {
				containers = append(containers, &pod.Spec.InitContainers[i])
			}

			err := injectDotNetSDK(test.DotNet, &pod, containers, test.runtime, v1alpha1.InstrumentationSpec{})
			if err != nil {
				assert.Equal(t, test.expected, pod)
				assert.Equal(t, test.err, err)
				return
			}

			for i := range pod.Spec.Containers {
				pod = injector.injectDefaultDotNetEnvVarsWrapper(pod, &pod.Spec.Containers[i], test.runtime)
			}
			for i := range pod.Spec.InitContainers {
				// Skip the instrumentation init container we added
				if pod.Spec.InitContainers[i].Name == dotnetInitContainerName {
					continue
				}
				pod = injector.injectDefaultDotNetEnvVarsWrapper(pod, &pod.Spec.InitContainers[i], test.runtime)
			}
			assert.Equal(t, test.expected, pod)
			assert.Equal(t, test.err, err)
		})
	}
}

// TestInjectDotNetSDKWindows verifies the Windows-specific injection path:
// - the init container uses xcopy against C:\autoinstrumentation
// - the shared emptyDir is mounted at C:\otel-auto-instrumentation-dotnet
// - both CORECLR_* (modern .NET) and COR_* (.NET Framework 4.x) env-var
//   families are set so the same injected block covers either runtime
// - all DOTNET_* paths use Windows-style backslashed paths
func TestInjectDotNetSDKWindows(t *testing.T) {
	inst := v1alpha1.Instrumentation{
		Spec: v1alpha1.InstrumentationSpec{
			DotNet: v1alpha1.DotNet{
				Image: "ghcr.io/signalfx/splunk-otel-dotnet/splunk-otel-dotnet:vX.Y.Z",
			},
		},
	}
	pod := corev1.Pod{
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "app"}},
		},
	}
	containers := []*corev1.Container{&pod.Spec.Containers[0]}

	err := injectDotNetSDK(inst.Spec.DotNet, &pod, containers, dotNetRuntimeWindows, inst.Spec)
	require.NoError(t, err)

	// Init container command must be the Windows xcopy form.
	require.Len(t, pod.Spec.InitContainers, 1)
	ic := pod.Spec.InitContainers[0]
	assert.Equal(t, dotnetInitContainerName, ic.Name)
	assert.Equal(t, []string{"cmd", "/S", "/C", `xcopy /E /I /Y /Q C:\autoinstrumentation\* C:\otel-auto-instrumentation-dotnet\`}, ic.Command)
	require.Len(t, ic.VolumeMounts, 1)
	assert.Equal(t, dotnetInstrMountPathWin, ic.VolumeMounts[0].MountPath)

	// App container mount path must be Windows-style too.
	require.Len(t, pod.Spec.Containers[0].VolumeMounts, 1)
	assert.Equal(t, dotnetInstrMountPathWin, pod.Spec.Containers[0].VolumeMounts[0].MountPath)

	// Env vars: apply the Windows default set and verify both profiler
	// families plus the Windows-pathed shared vars are present.
	injectDefaultDotNetEnvVars(&pod.Spec.Containers[0], dotNetRuntimeWindows)
	envMap := map[string]string{}
	for _, e := range pod.Spec.Containers[0].Env {
		envMap[e.Name] = e.Value
	}
	assert.Equal(t, "1", envMap[envDotNetCoreClrEnableProfiling])
	assert.Equal(t, dotNetCoreClrProfilerID, envMap[envDotNetCoreClrProfiler])
	assert.Equal(t, dotNetCoreClrProfilerWinPath, envMap[envDotNetCoreClrProfilerPath])
	assert.Equal(t, "1", envMap[envDotNetCorEnableProfiling])
	assert.Equal(t, dotNetCoreClrProfilerID, envMap[envDotNetCorProfiler])
	assert.Equal(t, dotNetCoreClrProfilerWinPath, envMap[envDotNetCorProfilerPath])
	assert.Equal(t, dotNetStartupHookWinPath, envMap[envDotNetStartupHook])
	assert.Equal(t, dotNetAdditionalDepsWinPath, envMap[envDotNetAdditionalDeps])
	assert.Equal(t, dotNetOTelAutoHomeWinPath, envMap[envDotNetOTelAutoHome])
	assert.Equal(t, dotNetSharedStoreWinPath, envMap[envDotNetSharedStore])
}

// TestIsWindowsPod covers the auto-detection helper used to default the
// runtime to win-x64 when a workload targets a Windows node pool but does
// not set the otel-dotnet-auto-runtime annotation explicitly.
func TestIsWindowsPod(t *testing.T) {
	tests := []struct {
		name string
		pod  corev1.Pod
		want bool
	}{
		{
			name: "nodeSelector kubernetes.io/os=windows",
			pod: corev1.Pod{Spec: corev1.PodSpec{
				NodeSelector: map[string]string{"kubernetes.io/os": "windows"},
			}},
			want: true,
		},
		{
			name: "nodeSelector kubernetes.io/os=linux",
			pod: corev1.Pod{Spec: corev1.PodSpec{
				NodeSelector: map[string]string{"kubernetes.io/os": "linux"},
			}},
			want: false,
		},
		{
			name: "nodeAffinity In windows",
			pod: corev1.Pod{Spec: corev1.PodSpec{
				Affinity: &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
					RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
						NodeSelectorTerms: []corev1.NodeSelectorTerm{{
							MatchExpressions: []corev1.NodeSelectorRequirement{{
								Key:      "kubernetes.io/os",
								Operator: corev1.NodeSelectorOpIn,
								Values:   []string{"windows"},
							}},
						}},
					},
				}},
			}},
			want: true,
		},
		{
			name: "no selector, no affinity",
			pod:  corev1.Pod{},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isWindowsPod(tt.pod))
		})
	}
}
