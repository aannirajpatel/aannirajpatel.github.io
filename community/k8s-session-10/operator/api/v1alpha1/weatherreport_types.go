package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// ConditionReady says whether the report shows the current weather for its city.
const ConditionReady = "Ready"

// WeatherReportSpec is what a person asks for.
type WeatherReportSpec struct {
	// City to report on, for example "Chapel Hill".
	// +kubebuilder:validation:MinLength=2
	// +kubebuilder:validation:MaxLength=80
	City string `json:"city"`
}

// WeatherReportStatus is what the controller found. People do not edit it.
type WeatherReportStatus struct {
	// Temperature right now, for example "10.1 C (50.2 F)".
	// +optional
	Temperature string `json:"temperature,omitempty"`
	// Weather in words, for example "light rain".
	// +optional
	Weather string `json:"weather,omitempty"`
	// Provider the weather came from.
	// +optional
	Provider string `json:"provider,omitempty"`
	// LastUpdated is when the weather was last fetched.
	// +optional
	LastUpdated *metav1.Time `json:"lastUpdated,omitempty"`
	// Conditions hold one entry, Ready. If something went wrong, its message says what.
	// +optional
	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// WeatherReport asks for the weather in one city.
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=wr
// +kubebuilder:printcolumn:name="City",type=string,JSONPath=`.spec.city`
// +kubebuilder:printcolumn:name="Temperature",type=string,JSONPath=`.status.temperature`
// +kubebuilder:printcolumn:name="Weather",type=string,JSONPath=`.status.weather`
// +kubebuilder:printcolumn:name="Provider",type=string,JSONPath=`.status.provider`
// +kubebuilder:printcolumn:name="Updated",type=date,JSONPath=`.status.lastUpdated`
type WeatherReport struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   WeatherReportSpec   `json:"spec"`
	Status WeatherReportStatus `json:"status,omitempty"`
}

// WeatherReportList is what "kubectl get weatherreports" receives.
// +kubebuilder:object:root=true
type WeatherReportList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []WeatherReport `json:"items"`
}
