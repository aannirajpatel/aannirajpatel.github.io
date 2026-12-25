// Package webhook changes Pods on their way into the cluster. NEW in Session 11.
package webhook

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	v1alpha1 "gdgchapelhill.dev/weather-operator/api/v1alpha1"
)

// Label on a Pod names the WeatherReport to inject, for example "chapel-hill".
const Label = "weather.gdgchapelhill.dev/inject"

// Injector adds the weather to Pods that ask for it with the label.
type Injector struct {
	Client client.Reader
}

// Handle gets the Pod as JSON before it is saved, and answers "allowed" plus a list of changes.
func (i *Injector) Handle(ctx context.Context, req admission.Request) admission.Response {
	// 1. Read the Pod out of the request.
	var pod corev1.Pod
	if err := json.Unmarshal(req.Object.Raw, &pod); err != nil {
		return admission.Errored(http.StatusBadRequest, err)
	}
	name := pod.Labels[Label]
	if name == "" {
		return admission.Allowed("no weather asked for")
	}

	// 2. Find the weather. If there is none, let the Pod in anyway: weather is nice to have.
	log := logf.Log.WithName("webhook").WithValues("report", name, "namespace", req.Namespace)
	var report v1alpha1.WeatherReport
	if err := i.Client.Get(ctx, client.ObjectKey{Namespace: req.Namespace, Name: name}, &report); err != nil {
		log.Info("no weather to inject", "reason", err.Error())
		return admission.Allowed("").WithWarnings(fmt.Sprintf("starting without weather: cannot read WeatherReport %q", name))
	}
	if report.Status.Temperature == "" {
		log.Info("no weather to inject", "reason", "the report is not ready")
		return admission.Allowed("").WithWarnings(fmt.Sprintf("starting without weather: WeatherReport %q is not ready", name))
	}

	// 3. Add it to every container and send back the difference.
	inject(&pod, &report)
	changed, err := json.Marshal(&pod)
	if err != nil {
		return admission.Errored(http.StatusInternalServerError, err)
	}
	log.Info("injected the weather", "pod", pod.Name+pod.GenerateName)
	return admission.PatchResponseFromRaw(req.Object.Raw, changed)
}

func inject(pod *corev1.Pod, report *v1alpha1.WeatherReport) {
	weather := []corev1.EnvVar{
		{Name: "WEATHER_CITY", Value: report.Spec.City},
		{Name: "WEATHER_TEMPERATURE", Value: report.Status.Temperature},
		{Name: "WEATHER_NOW", Value: report.Status.Weather},
	}
	for c := range pod.Spec.Containers {
		container := &pod.Spec.Containers[c]
		for _, env := range weather {
			exists := slices.ContainsFunc(container.Env, func(e corev1.EnvVar) bool { return e.Name == env.Name })
			if !exists { // never overwrite what the author of the Pod set
				container.Env = append(container.Env, env)
			}
		}
	}
}
