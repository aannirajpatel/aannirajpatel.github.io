// Package v1alpha1 holds the WeatherReport type.
// +kubebuilder:object:generate=true
// +groupName=weather.gdgchapelhill.dev
package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// GroupVersion is the "apiVersion" people write in their YAML.
var GroupVersion = schema.GroupVersion{Group: "weather.gdgchapelhill.dev", Version: "v1alpha1"}

// AddToScheme teaches a Go client about our types.
func AddToScheme(s *runtime.Scheme) error {
	s.AddKnownTypes(GroupVersion, &WeatherReport{}, &WeatherReportList{})
	metav1.AddToGroupVersion(s, GroupVersion)
	return nil
}
