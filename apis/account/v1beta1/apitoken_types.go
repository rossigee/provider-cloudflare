/*
Copyright 2025 The Crossplane Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1beta1

import (
	"github.com/crossplane/crossplane-runtime/v2/pkg/resource"
	xpv1 "github.com/crossplane/crossplane/apis/v2/core/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ApiTokenPermissionGroup references a Cloudflare permission group by ID.
type ApiTokenPermissionGroup struct {
	// ID is the permission group ID.
	// +kubebuilder:validation:Required
	ID string `json:"id"`
}

// ApiTokenPolicy defines a policy attached to an API token.
type ApiTokenPolicy struct {
	// Effect is the policy effect (allow or deny).
	// +kubebuilder:validation:Enum=allow;deny
	// +kubebuilder:default=allow
	// +optional
	Effect *string `json:"effect,omitempty"`

	// PermissionGroups are the permission groups granted by this policy.
	// +kubebuilder:validation:MinItems=1
	PermissionGroups []ApiTokenPermissionGroup `json:"permissionGroups"`

	// Resources is the resource scope for this policy, as a JSON-encoded
	// map string understood by the Cloudflare API (e.g.
	// {"com.cloudflare.api.account.*":"*"}).
	// +kubebuilder:validation:Required
	Resources map[string]string `json:"resources"`
}

// ApiTokenCondition defines optional IP/time conditions for a token.
type ApiTokenCondition struct {
	// RequestIPIn is a list of CIDRs the token may be used from.
	// +optional
	RequestIPIn []string `json:"requestIpIn,omitempty"`

	// RequestIPNotIn is a list of CIDRs the token may not be used from.
	// +optional
	RequestIPNotIn []string `json:"requestIpNotIn,omitempty"`
}

// ApiTokenParameters are the configurable fields of an ApiToken.
type ApiTokenParameters struct {
	// Name is the human-readable name of the token.
	// +kubebuilder:validation:Required
	Name string `json:"name"`

	// Policies attached to the token.
	// +kubebuilder:validation:MinItems=1
	Policies []ApiTokenPolicy `json:"policies"`

	// Condition optionally restricts token use by source IP.
	// +optional
	Condition *ApiTokenCondition `json:"condition,omitempty"`

	// ExpiresOn is an optional expiry time (RFC3339).
	// +optional
	ExpiresOn *string `json:"expiresOn,omitempty"`

	// NotBefore is an optional not-before time (RFC3339).
	// +optional
	NotBefore *string `json:"notBefore,omitempty"`
}

// ApiTokenObservation are the observable fields of an ApiToken.
type ApiTokenObservation struct {
	// ID is the Cloudflare token ID.
	ID string `json:"id,omitempty"`

	// Status is the token status.
	Status string `json:"status,omitempty"`

	// IssuedOn is when the token was issued.
	// +optional
	IssuedOn *metav1.Time `json:"issuedOn,omitempty"`

	// ModifiedOn is when the token was last modified.
	// +optional
	ModifiedOn *metav1.Time `json:"modifiedOn,omitempty"`
}

// A ApiTokenSpec defines the desired state of an ApiToken.
type ApiTokenSpec struct {
	xpv1.ManagedResourceSpec `json:",inline"`
	ForProvider              ApiTokenParameters `json:"forProvider"`
}

// A ApiTokenStatus represents the observed state of an ApiToken.
type ApiTokenStatus struct {
	xpv1.ManagedResourceStatus `json:",inline"`
	AtProvider                 ApiTokenObservation `json:"atProvider,omitempty"`
}

// +kubebuilder:object:root=true

// An ApiToken is a Cloudflare API token managed by Crossplane.
// The token secret value is published to the connection secret key "token" on creation.
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="READY",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="SYNCED",type="string",JSONPath=".status.conditions[?(@.type=='Synced')].status"
// +kubebuilder:printcolumn:name="EXTERNAL-NAME",type="string",JSONPath=".metadata.annotations.crossplane.io/external-name"
// +kubebuilder:printcolumn:name="AGE",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:resource:scope=Namespaced,categories={crossplane,managed,cloudflare}
type ApiToken struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:",inline"`

	Spec   ApiTokenSpec   `json:"spec"`
	Status ApiTokenStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// ApiTokenList contains a list of ApiToken
type ApiTokenList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:",inline"`
	Items           []ApiToken `json:"items"`
}

// GetCondition gets the condition from the resource status.
func (mg *ApiToken) GetCondition(ct xpv1.ConditionType) xpv1.Condition {
	return mg.Status.GetCondition(ct)
}

// SetConditions sets the conditions on the resource status.
func (mg *ApiToken) SetConditions(c ...xpv1.Condition) {
	mg.Status.SetConditions(c...)
}

// GetManagementPolicies gets the management policies for the resource.
func (mg *ApiToken) GetManagementPolicies() xpv1.ManagementPolicies {
	return mg.Spec.ManagementPolicies
}

// SetManagementPolicies sets the management policies for the resource.
func (mg *ApiToken) SetManagementPolicies(mp xpv1.ManagementPolicies) {
	mg.Spec.ManagementPolicies = mp
}

// GetItems returns the list items.
func (l *ApiTokenList) GetItems() []resource.Managed {
	items := make([]resource.Managed, len(l.Items))
	for i := range l.Items {
		items[i] = &l.Items[i]
	}
	return items
}
