/*
Copyright 2021 The Kubernetes Authors.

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

// Package ibmcsidriver ...
package ibmcsidriver

import (
	"fmt"
	"strings"
	"testing"

	"github.com/IBM/ibm-csi-common/pkg/utils"
	"github.com/IBM/ibmcloud-volume-interface/config"
	"github.com/IBM/ibmcloud-volume-interface/lib/provider"
	cloudProvider "github.com/IBM/ibmcloud-volume-vpc/pkg/ibmcloudprovider"
	csi "github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/stretchr/testify/assert"
)

const (
	exceededZoneName      = "testzone-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	exceededRegionName    = "us-south-test-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	exceededResourceGID   = "myresourcegroups-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	exceededEncryptionKey = "key-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

func TestGetRequestedCapacity(t *testing.T) {
	testCases := []struct {
		testCaseName  string
		capRange      *csi.CapacityRange
		profileName   string
		expectedValue int64
		expectedError error
	}{
		{
			testCaseName:  "Check minimum size supported by volume provider in case of nil passed as input for sdp profile",
			capRange:      nil,
			profileName:   "sdp",
			expectedValue: MinimumSDPVolumeSizeInBytes,
			expectedError: nil,
		},
		{
			testCaseName:  "Check minimum size supported by volume provider in case of lower value passed as input for sdp profile",
			capRange:      &csi.CapacityRange{RequiredBytes: 1024},
			profileName:   "sdp",
			expectedValue: MinimumSDPVolumeSizeInBytes,
			expectedError: nil,
		},
		{
			testCaseName:  "Check minimum size supported by volume provider in case of nil passed as input",
			capRange:      &csi.CapacityRange{},
			profileName:   "custom",
			expectedValue: utils.MinimumVolumeSizeInBytes,
			expectedError: nil,
		},
		{
			testCaseName:  "Capacity range is nil",
			capRange:      nil,
			profileName:   "general-purpose",
			expectedValue: utils.MinimumVolumeSizeInBytes,
			expectedError: nil,
		},
		{
			testCaseName: "Check minimum size supported by volume provider",
			capRange: &csi.CapacityRange{RequiredBytes: 1024,
				LimitBytes: utils.MinimumVolumeSizeInBytes},
			profileName:   "custom",
			expectedValue: utils.MinimumVolumeSizeInBytes,
			expectedError: nil,
		},
		{
			testCaseName: "Check size passed as actual value",
			capRange: &csi.CapacityRange{RequiredBytes: 11811160064,
				LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes}, // MinimumVolumeSizeInBytes->10737418240
			profileName:   "custom",
			expectedValue: 11811160064,
			expectedError: nil,
		},
		{
			testCaseName: "Expected error check-success",
			capRange: &csi.CapacityRange{RequiredBytes: 1073741824 * 30,
				LimitBytes: utils.MinimumVolumeSizeInBytes}, // MinimumVolumeSizeInBytes->10737418240
			profileName:   "custom",
			expectedValue: 0,
			expectedError: fmt.Errorf("limit bytes %v is less than required bytes %v", utils.MinimumVolumeSizeInBytes, 1073741824*30),
		},
		{
			testCaseName: "Expected error check against limit byte-success",
			capRange: &csi.CapacityRange{RequiredBytes: utils.MinimumVolumeSizeInBytes - 100,
				LimitBytes: 10737418230}, // MinimumVolumeSizeInBytes->10737418240
			profileName:   "custom",
			expectedValue: 0,
			expectedError: fmt.Errorf("limit bytes %v is less than minimum volume size: %v", 10737418230, utils.MinimumVolumeSizeInBytes),
		},
	}

	for _, testcase := range testCases {
		t.Run(testcase.testCaseName, func(t *testing.T) {
			sizeCap, err := getRequestedCapacity(testcase.capRange, testcase.profileName)
			if testcase.expectedError != nil {
				assert.Equal(t, err, testcase.expectedError)
			} else {
				expectedValue := testcase.expectedValue
				if sizeCap != expectedValue {
					t.Fatalf("Response expected: %v, got: %v", expectedValue, sizeCap)
				} else {
					assert.Equal(t, sizeCap, expectedValue)
				}
			}
		})
	}
}

func TestAreVolumeCapabilitiesSupported(t *testing.T) {
	testCases := []struct {
		testCaseName  string
		volumeCap     []*csi.VolumeCapability
		expectedValue bool
	}{
		{
			testCaseName:  "Supported volume capability-success",
			volumeCap:     []*csi.VolumeCapability{{AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER}}},
			expectedValue: true,
		},
		{
			testCaseName:  "Unsupported volume capability",
			volumeCap:     []*csi.VolumeCapability{{AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY}}},
			expectedValue: false,
		},
	}

	// Setup test driver
	icDriver := initIBMCSIDriver(t)
	if icDriver == nil {
		t.Fatalf("Failed to setup IBM CSI Driver")
	}

	for _, testcase := range testCases {
		t.Run(testcase.testCaseName, func(t *testing.T) {
			status := areVolumeCapabilitiesSupported(testcase.volumeCap, icDriver.vcap)
			assert.Equal(t, testcase.expectedValue, status)
		})
	}
}

func isVolumeSame(expected *provider.Volume, actual *provider.Volume) bool {
	if actual == nil && expected == nil {
		return true
	}

	if actual == nil || expected == nil {
		return false
	}
	return *actual.Name == *expected.Name &&
		*actual.Capacity == *expected.Capacity &&
		actual.Az == expected.Az &&
		actual.Region == expected.Region
}

func TestGetVolumeParameters(t *testing.T) {
	volumeName := "volName"
	volumeSize := 11
	noIops := ""
	testCases := []struct {
		testCaseName   string
		request        *csi.CreateVolumeRequest
		expectedVolume *provider.Volume
		expectedStatus bool
		expectedError  error
	}{
		{
			testCaseName: "Valid create volume request-success",
			request: &csi.CreateVolumeRequest{Name: volumeName, CapacityRange: &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				VolumeCapabilities: []*csi.VolumeCapability{{AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER}}},
				Parameters: map[string]string{Profile: "general-purpose",
					Zone:          "testzone",
					Region:        "us-south-test",
					Tag:           "test-tag",
					ResourceGroup: "myresourcegroups",
					Encrypted:     "false",
					EncryptionKey: "key",
					ClassVersion:  "",
					Generation:    "generation",
					IOPS:          noIops,
				},
			},
			expectedVolume: &provider.Volume{Name: &volumeName,
				Capacity: &volumeSize,
				VPCVolume: provider.VPCVolume{
					Tags:          []string{createdByIBM},
					Profile:       &provider.Profile{Name: "general-purpose"},
					ResourceGroup: &provider.ResourceGroup{ID: "myresourcegroups"},
				},
				Region: "us-south-test",
				Iops:   nil,
				Az:     "testzone",
			},
			expectedStatus: true,
			expectedError:  nil,
		},
		{
			testCaseName: "Create volume with iops on tier profile ignores iops and succeeds",
			request: &csi.CreateVolumeRequest{
				Name:               volumeName,
				CapacityRange:      &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				VolumeCapabilities: []*csi.VolumeCapability{{AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER}}},
				Parameters: map[string]string{
					Profile:       "5iops-tier",
					Zone:          "testzone",
					Region:        "us-south-test",
					ResourceGroup: "myresourcegroups",
					IOPS:          "3000",
				},
			},
			expectedVolume: &provider.Volume{
				Name:     &volumeName,
				Capacity: &volumeSize,
				VPCVolume: provider.VPCVolume{
					Tags:          []string{createdByIBM},
					Profile:       &provider.Profile{Name: "5iops-tier"},
					ResourceGroup: &provider.ResourceGroup{ID: "myresourcegroups"},
				},
				Region: "us-south-test",
				Iops:   nil,
				Az:     "testzone",
			},
			expectedStatus: true,
			expectedError:  nil,
		},
		{
			testCaseName: "Create volume with VAC on non-SDP profile fails",
			request: &csi.CreateVolumeRequest{
				Name:               volumeName,
				CapacityRange:      &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				VolumeCapabilities: []*csi.VolumeCapability{{AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER}}},
				Parameters: map[string]string{
					Profile: "5iops-tier",
				},
				MutableParameters: map[string]string{
					IOPS: "3000",
				},
			},
			expectedVolume: nil,
			expectedStatus: false,
			expectedError:  fmt.Errorf("VolumeAttributesClass is supported only for %s profile, volume profile is %q; please remove the volumeAttributesClassName from the PVC", SDPProfile, "5iops-tier"),
		},
		{
			testCaseName: "Valid create volume with VAC mutable parameters",
			request: &csi.CreateVolumeRequest{
				Name:               volumeName,
				CapacityRange:      &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				VolumeCapabilities: []*csi.VolumeCapability{{AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER}}},
				Parameters: map[string]string{
					Profile:       "sdp",
					Zone:          "testzone",
					Region:        "us-south-test",
					ResourceGroup: "myresourcegroups",
				},
				MutableParameters: map[string]string{
					IOPS:       "4000",
					Throughput: "2000",
				},
			},
			expectedVolume: &provider.Volume{
				Name:     &volumeName,
				Capacity: &volumeSize,
				VPCVolume: provider.VPCVolume{
					Tags:          []string{createdByIBM},
					Profile:       &provider.Profile{Name: "sdp"},
					ResourceGroup: &provider.ResourceGroup{ID: "myresourcegroups"},
					Bandwidth:     2000,
				},
				Region: "us-south-test",
				Iops:   func() *string { s := "4000"; return &s }(),
				Az:     "testzone",
			},
			expectedStatus: true,
			expectedError:  nil,
		},
		{
			testCaseName: "Create volume with invalid VAC mutable parameter fails",
			request: &csi.CreateVolumeRequest{
				Name:               volumeName,
				CapacityRange:      &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				VolumeCapabilities: []*csi.VolumeCapability{{AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER}}},
				Parameters: map[string]string{
					Profile: "sdp",
				},
				MutableParameters: map[string]string{
					"invalid-param": "value",
				},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("parameter 'invalid-param' is not supported in VolumeAttributesClass for %s profile; supported parameters are: %s", SDPProfile, strings.Join(SupportedVACParams[SDPProfile], ", ")),
		},
		{
			testCaseName:   "Wrong profile name",
			request:        &csi.CreateVolumeRequest{Parameters: map[string]string{Profile: "wrong-profile"}},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("%s:<%v> unsupported profile. Supported profiles are: %v", Profile, "wrong-profile", SupportedProfile),
		},
		{
			testCaseName: "Max length exceeded for zone name",
			request: &csi.CreateVolumeRequest{Parameters: map[string]string{
				Zone: exceededZoneName,
			},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("%s:<%v> exceeds %d chars", Zone, exceededZoneName, ZoneNameMaxLen),
		},
		{
			testCaseName: "Max length exceeded for region name",
			request: &csi.CreateVolumeRequest{Parameters: map[string]string{
				Region: exceededRegionName,
			},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("%s:<%v> exceeds %d chars", Region, exceededRegionName, RegionMaxLen),
		},
		{
			testCaseName: "Max length exceeded for resource group ID",
			request: &csi.CreateVolumeRequest{Parameters: map[string]string{
				ResourceGroup: exceededResourceGID,
			},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("%s:<%v> exceeds %d chars", ResourceGroup, exceededResourceGID, ResourceGroupIDMaxLen),
		},
		{
			testCaseName: "Wrong encrypted key's value",
			request: &csi.CreateVolumeRequest{Parameters: map[string]string{
				Encrypted: "noTrueNoFalse",
			},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("'<%v>' is invalid, value of '%s' should be [true|false]", "noTrueNoFalse", Encrypted),
		},
		{
			testCaseName: "Max length exceeded for encryption key",
			request: &csi.CreateVolumeRequest{Parameters: map[string]string{
				EncryptionKey: exceededEncryptionKey,
			},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("%s: exceeds %d bytes", EncryptionKey, EncryptionKeyMaxLen),
		},
		{
			testCaseName: "Unsupported parameter",
			request: &csi.CreateVolumeRequest{Parameters: map[string]string{
				"NotDefineParam": "value",
			},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("<%s> is an invalid parameter", "NotDefineParam"),
		},
		{
			testCaseName: "Invalid capacity range",
			request: &csi.CreateVolumeRequest{Name: volumeName, CapacityRange: &csi.CapacityRange{RequiredBytes: 1073741824 * 30, LimitBytes: utils.MinimumVolumeSizeInBytes},
				Parameters: map[string]string{Profile: "10iops-tier",
					IOPS: "10",
				},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("invalid PVC capacity size: '%v'", fmt.Errorf("limit bytes %v is less than required bytes %v", utils.MinimumVolumeSizeInBytes, 1073741824*30)),
		},
		{
			testCaseName: "Override parameter with secrets-wrong secret parameter",
			request: &csi.CreateVolumeRequest{Name: volumeName, CapacityRange: &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				VolumeCapabilities: []*csi.VolumeCapability{{AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER}}},
				Parameters:         map[string]string{Profile: "general-purpose"},
				Secrets:            map[string]string{"NotSupportedSecretParam": "value"},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("<%s> is an invalid parameter", "NotSupportedSecretParam"),
		},
		{
			testCaseName: "Empty volume capabilities",
			request: &csi.CreateVolumeRequest{Name: volumeName, CapacityRange: &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				VolumeCapabilities: nil,
				Parameters:         map[string]string{Profile: "general-purpose"},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("volume capabilities are empty"),
		},
		{
			testCaseName: "Throughput invalid integer value",
			request: &csi.CreateVolumeRequest{Parameters: map[string]string{
				Throughput: "not-an-int",
			},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("'<%v>' is invalid, value of '%s' should be an int32 type", "not-an-int", Throughput),
		},
		{
			testCaseName: "Unsupported fstype in volume capabilities",
			request: &csi.CreateVolumeRequest{Name: volumeName, CapacityRange: &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				VolumeCapabilities: []*csi.VolumeCapability{{
					AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{FsType: "unsupportedfs"}},
					AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER},
				}},
				Parameters: map[string]string{Profile: "general-purpose", Zone: "testzone"},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("unsupported fstype <%s>. Supported types: %v", "unsupportedfs", SupportedFS),
		},
		{
			testCaseName: "Region and Zone not given as parameter from SC",
			request: &csi.CreateVolumeRequest{Name: volumeName, CapacityRange: &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				VolumeCapabilities: []*csi.VolumeCapability{{AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER}}},
				Parameters: map[string]string{Profile: "general-purpose",
					Tag:           "test-tag",
					ResourceGroup: "myresourcegroups",
					Encrypted:     "false",
					EncryptionKey: "key",
					ClassVersion:  "",
					Generation:    "generation",
					IOPS:          noIops,
				},
				AccessibilityRequirements: &csi.TopologyRequirement{Preferred: []*csi.Topology{{Segments: map[string]string{
					utils.NodeRegionLabel: "myregion",
					utils.NodeZoneLabel:   "myzone",
				},
				},
				},
				},
			},
			expectedVolume: &provider.Volume{Name: &volumeName,
				Capacity: &volumeSize,
				VPCVolume: provider.VPCVolume{
					Tags:          []string{createdByIBM},
					Profile:       &provider.Profile{Name: "general-purpose"},
					ResourceGroup: &provider.ResourceGroup{ID: "myresourcegroups"},
				},
				Iops: &noIops,
				Az:   "myzone",
			},
			expectedStatus: true,
			expectedError:  nil,
		},
	}

	// Set up
	// Creating test logger
	logger, teardown := cloudProvider.GetTestLogger(t)
	defer teardown()

	testConfig := &config.Config{
		Server: &config.ServerConfig{
			DebugTrace: true,
		},
		VPC: &config.VPCProviderConfig{
			Enabled:              true,
			VPCBlockProviderName: "vpc-classic",
			EndpointURL:          "TestEndpointURL",
			VPCTimeout:           "30s",
			MaxRetryAttempt:      5,
			MaxRetryGap:          10,
			APIVersion:           "TestAPIVersion",
			ResourceGroupID:      "10000000",
		},
		IKS: &config.IKSConfig{
			Enabled:              true,
			IKSBlockProviderName: "iks-block",
		},
	}

	for _, testcase := range testCases {
		t.Run(testcase.testCaseName, func(t *testing.T) {
			actualVolume, err := getVolumeParameters(logger, testcase.request, testConfig)
			if testcase.expectedError != nil {
				assert.Equal(t, err, testcase.expectedError)
			} else {
				assert.Equal(t, testcase.expectedStatus, isVolumeSame(testcase.expectedVolume, actualVolume))
			}
		})
	}
}

// TestGetVolumeParametersIOPS checks the iops storage class parameter per profile.
// isVolumeSame does not compare Iops, so it is asserted here directly.
func TestGetVolumeParametersIOPS(t *testing.T) {
	logger, teardown := cloudProvider.GetTestLogger(t)
	defer teardown()

	testConfig := &config.Config{
		VPC: &config.VPCProviderConfig{ResourceGroupID: "10000000"},
	}

	testCases := []struct {
		profile  string
		wantIops bool
	}{
		{profile: CustomProfile, wantIops: true},
		{profile: SDPProfile, wantIops: true},
		{profile: "general-purpose", wantIops: false},
		{profile: "5iops-tier", wantIops: false},
		{profile: "10iops-tier", wantIops: false},
	}

	for _, tc := range testCases {
		t.Run(tc.profile, func(t *testing.T) {
			req := &csi.CreateVolumeRequest{
				Name:               "volName",
				CapacityRange:      &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				VolumeCapabilities: []*csi.VolumeCapability{{AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER}}},
				Parameters: map[string]string{
					Profile:       tc.profile,
					Zone:          "testzone",
					Region:        "us-south-test",
					ResourceGroup: "myresourcegroups",
					IOPS:          "400",
				},
			}
			vol, err := getVolumeParameters(logger, req, testConfig)
			if !assert.NoError(t, err) {
				return
			}
			if tc.wantIops {
				if assert.NotNil(t, vol.Iops) {
					assert.Equal(t, "400", *vol.Iops)
				}
			} else {
				assert.Nil(t, vol.Iops)
			}
		})
	}
}

// TestGetVolumeParametersPrecedence checks the create time precedence of iops and throughput:
// StorageClass, then secrets, then VolumeAttributesClass, the later source overwrites the earlier one.
// isVolumeSame does not compare Iops or Bandwidth, so they are asserted here directly.
func TestGetVolumeParametersPrecedence(t *testing.T) {
	logger, teardown := cloudProvider.GetTestLogger(t)
	defer teardown()

	testConfig := &config.Config{
		VPC: &config.VPCProviderConfig{ResourceGroupID: "10000000"},
	}

	scParams := map[string]string{
		Profile:       SDPProfile,
		Zone:          "testzone",
		Region:        "us-south-test",
		ResourceGroup: "myresourcegroups",
		IOPS:          "1000",
		Throughput:    "1000",
	}
	secrets := map[string]string{IOPS: "2000", Throughput: "2000"}
	vacParams := map[string]string{IOPS: "4000", Throughput: "3000"}

	testCases := []struct {
		name          string
		secrets       map[string]string
		vac           map[string]string
		wantIops      string
		wantBandwidth int32
	}{
		{name: "StorageClass only", wantIops: "1000", wantBandwidth: 1000},
		{name: "secrets override StorageClass", secrets: secrets, wantIops: "2000", wantBandwidth: 2000},
		{name: "VAC overrides StorageClass", vac: vacParams, wantIops: "4000", wantBandwidth: 3000},
		{name: "VAC overrides secrets and StorageClass", secrets: secrets, vac: vacParams, wantIops: "4000", wantBandwidth: 3000},
		{name: "VAC iops only keeps secret throughput", secrets: secrets, vac: map[string]string{IOPS: "4000"}, wantIops: "4000", wantBandwidth: 2000},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := &csi.CreateVolumeRequest{
				Name:               "volName",
				CapacityRange:      &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				VolumeCapabilities: []*csi.VolumeCapability{{AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER}}},
				Parameters:         scParams,
				Secrets:            tc.secrets,
				MutableParameters:  tc.vac,
			}
			vol, err := getVolumeParameters(logger, req, testConfig)
			if !assert.NoError(t, err) {
				return
			}
			if assert.NotNil(t, vol.Iops) {
				assert.Equal(t, tc.wantIops, *vol.Iops)
			}
			assert.Equal(t, tc.wantBandwidth, vol.Bandwidth)
		})
	}
}

func TestOverrideParams(t *testing.T) {
	volumeName := "volName"
	volumeSize := 11 // in Gib which is equal to 11811160064 byte
	noIops := ""
	iops110 := "110"
	testCases := []struct {
		testCaseName   string
		request        *csi.CreateVolumeRequest
		expectedVolume *provider.Volume
		expectedStatus bool
		expectedError  error
	}{
		{
			testCaseName: "Valid overwrite-success",
			request: &csi.CreateVolumeRequest{Name: volumeName, CapacityRange: &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				VolumeCapabilities: []*csi.VolumeCapability{{AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER}}},
				Parameters: map[string]string{Profile: "general-purpose",
					Zone:          "testzone",
					Region:        "us-south-test",
					Tag:           "test",
					ResourceGroup: "myresourcegroups",
					Encrypted:     "false",
					EncryptionKey: "123",
					IOPS:          noIops,
				},
				Secrets: map[string]string{
					Zone:          "secret-zone",
					Region:        "secret-us-south-test",
					Tag:           "secret-tag",
					ResourceGroup: "secret-rg",
					Encrypted:     "false",
					EncryptionKey: "1231",
					IOPS:          noIops,
				},
			},
			expectedVolume: &provider.Volume{Name: &volumeName,
				Capacity: &volumeSize,
				VPCVolume: provider.VPCVolume{
					Tags:          []string{createdByIBM},
					Profile:       &provider.Profile{Name: "general-purpose"},
					ResourceGroup: &provider.ResourceGroup{ID: "secret-rg"},
				},
				Region: "secret-us-south-test",
				Iops:   &noIops,
				Az:     "secret-zone",
			},
			expectedStatus: true,
			expectedError:  nil,
		},
		{
			testCaseName: "Secret wrong encrypted value",
			request: &csi.CreateVolumeRequest{Name: volumeName, CapacityRange: &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				Secrets: map[string]string{
					Encrypted: "false11",
				},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("<%v> is invalid, value for '%s' should be [true|false]", "false11", Encrypted),
		},
		{
			testCaseName: "Resource group ID size exceeded",
			request: &csi.CreateVolumeRequest{Name: volumeName, CapacityRange: &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				Secrets: map[string]string{
					ResourceGroup: exceededResourceGID,
				},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("%s:<%v> exceeds %d bytes", ResourceGroup, exceededResourceGID, ResourceGroupIDMaxLen),
		},
		{
			testCaseName: "Encryption key size exceeded",
			request: &csi.CreateVolumeRequest{Name: volumeName, CapacityRange: &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				Secrets: map[string]string{
					EncryptionKey: exceededEncryptionKey,
				},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("%s exceeds %d bytes", EncryptionKey, EncryptionKeyMaxLen),
		},
		{
			testCaseName: "Zone key size exceeded",
			request: &csi.CreateVolumeRequest{Name: volumeName, CapacityRange: &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				Secrets: map[string]string{
					Zone: exceededZoneName,
				},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("%s:<%v> exceeds %d chars", Zone, exceededZoneName, ZoneNameMaxLen),
		},
		{
			testCaseName: "Region key size exceeded",
			request: &csi.CreateVolumeRequest{Name: volumeName, CapacityRange: &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				Secrets: map[string]string{
					Region: exceededRegionName,
				},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("%s:<%v> exceeds %d chars", Region, exceededRegionName, RegionMaxLen),
		},
		{
			testCaseName: "Valid IOPS for custom class",
			request: &csi.CreateVolumeRequest{Name: volumeName, CapacityRange: &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				Parameters: map[string]string{Profile: "custom",
					Zone:          "testzone",
					Region:        "us-south-test",
					Tag:           "test",
					ResourceGroup: "myresourcegroups",
					Encrypted:     "false",
					EncryptionKey: "123",
					IOPS:          noIops,
				},
				Secrets: map[string]string{
					IOPS: iops110,
				},
			},
			expectedVolume: &provider.Volume{Name: &volumeName,
				Capacity: &volumeSize,
				VPCVolume: provider.VPCVolume{
					Tags:          []string{createdByIBM},
					Profile:       &provider.Profile{Name: "custom"},
					ResourceGroup: &provider.ResourceGroup{ID: "myresourcegroups"},
				},
				Az:   "testzone",
				Iops: &iops110,
			},
			expectedStatus: true,
			expectedError:  nil,
		},
		{
			testCaseName: "Nil volume as input/output",
			request: &csi.CreateVolumeRequest{Name: volumeName, CapacityRange: &csi.CapacityRange{RequiredBytes: 11811160064, LimitBytes: utils.MinimumVolumeSizeInBytes + utils.MinimumVolumeSizeInBytes},
				Parameters: map[string]string{Profile: "custom"},
				Secrets: map[string]string{
					IOPS: iops110,
				},
			},
			expectedVolume: nil,
			expectedStatus: true,
			expectedError:  fmt.Errorf("invalid volume parameter"),
		},
		{
			testCaseName: "Throughput secret invalid integer value",
			request: &csi.CreateVolumeRequest{Name: volumeName,
				Secrets: map[string]string{
					Throughput: "not-a-number",
				},
			},
			expectedVolume: &provider.Volume{},
			expectedStatus: true,
			expectedError:  fmt.Errorf("'<%v>' is invalid, value of '%s' should be an int32 type", "not-a-number", Throughput),
		},
	}

	testConfig := &config.Config{
		Server: &config.ServerConfig{
			DebugTrace: true,
		},
		VPC: &config.VPCProviderConfig{
			Enabled:              true,
			VPCBlockProviderName: "vpc-classic",
			EndpointURL:          "TestEndpointURL",
			VPCTimeout:           "30s",
			MaxRetryAttempt:      5,
			MaxRetryGap:          10,
			APIVersion:           "TestAPIVersion",
			ResourceGroupID:      "10000000",
		},
		IKS: &config.IKSConfig{
			Enabled:              true,
			IKSBlockProviderName: "iks-block",
		},
	}

	// Creating test logger
	logger, teardown := cloudProvider.GetTestLogger(t)
	defer teardown()

	for _, testcase := range testCases {
		t.Run(testcase.testCaseName, func(t *testing.T) {
			volumeOut := testcase.expectedVolume
			err := overrideParams(logger, testcase.request, testConfig, volumeOut)
			if testcase.expectedError != nil {
				assert.Equal(t, err, testcase.expectedError)
			} else {
				assert.Equal(t, testcase.expectedStatus, isVolumeSame(testcase.expectedVolume, volumeOut))
			}
		})
	}
}

func isCSIResponseSame(expectedVolume *csi.CreateVolumeResponse, actualCSIVolume *csi.CreateVolumeResponse) bool {
	if expectedVolume == nil && actualCSIVolume == nil {
		return true
	}

	if expectedVolume == nil || actualCSIVolume == nil {
		return false
	}
	fmt.Println(expectedVolume.Volume)
	fmt.Println(actualCSIVolume.Volume)
	return expectedVolume.Volume.VolumeId == actualCSIVolume.Volume.VolumeId &&
		expectedVolume.Volume.CapacityBytes == actualCSIVolume.Volume.CapacityBytes &&
		expectedVolume.Volume.GetAccessibleTopology()[0].GetSegments()[utils.NodeRegionLabel] == actualCSIVolume.Volume.GetAccessibleTopology()[0].GetSegments()[utils.NodeRegionLabel] &&
		expectedVolume.Volume.GetAccessibleTopology()[0].GetSegments()[utils.NodeZoneLabel] == actualCSIVolume.Volume.GetAccessibleTopology()[0].GetSegments()[utils.NodeZoneLabel]
}

func TestCheckIfVolumeExists(t *testing.T) {
}

func TestCreateCSIVolumeResponse(t *testing.T) {
	volumeID := "volID"
	threeIops := "3"
	testCases := []struct {
		testCaseName   string
		requestVol     provider.Volume
		requestCap     int64
		requestZones   []string
		clusterID      string
		expectedVolume *csi.CreateVolumeResponse
		expectedStatus bool
	}{
		{
			testCaseName: "Valid volume response",
			requestVol: provider.Volume{VolumeID: volumeID,
				VPCVolume: provider.VPCVolume{
					Tags:          []string{createdByIBM},
					Profile:       &provider.Profile{Name: "general-purpose"},
					ResourceGroup: &provider.ResourceGroup{ID: "myresourcegroups"},
				},
				Region: "us-south-test",
				Iops:   &threeIops,
				Az:     "testzone",
			},
			requestCap:   20,
			clusterID:    "1234",
			requestZones: []string{"", ""},
			expectedVolume: &csi.CreateVolumeResponse{
				Volume: &csi.Volume{
					CapacityBytes: 20,
					VolumeId:      volumeID,
					VolumeContext: map[string]string{VolumeIDLabel: volumeID, IOPSLabel: threeIops, utils.NodeRegionLabel: "us-south-test", utils.NodeZoneLabel: "testzone"},
					AccessibleTopology: []*csi.Topology{{
						Segments: map[string]string{
							utils.NodeRegionLabel: "us-south-test",
							utils.NodeZoneLabel:   "testzone",
						},
					},
					},
				},
			},
			expectedStatus: true,
		},
		{
			testCaseName: "Valid volume response with region in vol request empty",
			requestVol: provider.Volume{VolumeID: volumeID,
				VPCVolume: provider.VPCVolume{
					Tags:          []string{createdByIBM},
					Profile:       &provider.Profile{Name: "general-purpose"},
					ResourceGroup: &provider.ResourceGroup{ID: "myresourcegroups"},
				},
				Iops: &threeIops,
				Az:   "testzone",
			},
			requestCap:   20,
			clusterID:    "1234",
			requestZones: []string{"", ""},
			expectedVolume: &csi.CreateVolumeResponse{
				Volume: &csi.Volume{
					CapacityBytes: 20,
					VolumeId:      volumeID,
					VolumeContext: map[string]string{VolumeIDLabel: volumeID, IOPSLabel: threeIops, utils.NodeRegionLabel: "my-region", utils.NodeZoneLabel: "testzone"},
					AccessibleTopology: []*csi.Topology{{
						Segments: map[string]string{
							utils.NodeRegionLabel: "testregion",
							utils.NodeZoneLabel:   "testzone",
						},
					},
					},
				},
			},
			expectedStatus: true,
		},
	}
	// Setup test driver
	icDriver := initIBMCSIDriver(t)
	if icDriver == nil {
		t.Fatalf("Failed to setup IBM CSI Driver")
	}

	for _, testcase := range testCases {
		t.Run(testcase.testCaseName, func(t *testing.T) {
			actualCSIVolume := createCSIVolumeResponse(testcase.requestVol, testcase.requestCap, testcase.requestZones, testcase.clusterID, icDriver.region)
			assert.Equal(t, testcase.expectedStatus, isCSIResponseSame(testcase.expectedVolume, actualCSIVolume))
		})
	}
}

func isControllerPublishVolume(expected *csi.ControllerPublishVolumeResponse, actual *csi.ControllerPublishVolumeResponse) bool {
	if expected == nil && actual == nil {
		return true
	}

	if expected == nil || actual == nil {
		return false
	}

	return expected.PublishContext[PublishInfoVolumeID] == actual.PublishContext[PublishInfoVolumeID]
}

func TestCreateControllerPublishVolumeResponse(t *testing.T) {
	testCases := []struct {
		testCaseName              string
		requestVolAttResponse     provider.VolumeAttachmentResponse
		extraPublishInfo          map[string]string
		expectedCtlPubVolResponse *csi.ControllerPublishVolumeResponse
		expectedStatus            bool
	}{
		{
			testCaseName: "Valid controller volume response",
			requestVolAttResponse: provider.VolumeAttachmentResponse{
				Status: "available",
				VolumeAttachmentRequest: provider.VolumeAttachmentRequest{
					VolumeID:            "volumeID",
					InstanceID:          "instanceID",
					VPCVolumeAttachment: &provider.VolumeAttachment{DevicePath: "/dev/xbv"},
				},
			},
			extraPublishInfo: map[string]string{},
			expectedCtlPubVolResponse: &csi.ControllerPublishVolumeResponse{
				PublishContext: map[string]string{
					PublishInfoVolumeID:   "volumeID",
					PublishInfoNodeID:     "instanceID",
					PublishInfoStatus:     "available",
					PublishInfoDevicePath: "/dev/xbv",
				},
			},
			expectedStatus: true,
		},
	}

	for _, testcase := range testCases {
		t.Run(testcase.testCaseName, func(t *testing.T) {
			actualCtlPubVol := createControllerPublishVolumeResponse(testcase.requestVolAttResponse, testcase.extraPublishInfo)
			assert.Equal(t, testcase.expectedStatus, isControllerPublishVolume(testcase.expectedCtlPubVolResponse, actualCtlPubVol))
		})
	}
}

func TestPickTargetTopologyParams(t *testing.T) {
	//pickTargetTopologyParams(top *csi.TopologyRequirement) (map[string]string, error)
	testCases := []struct {
		testCaseName    string
		requestTopology *csi.TopologyRequirement
		expectedOutput  map[string]string
		expectedError   error
	}{
		{
			testCaseName: "Valid pick target for topology",
			requestTopology: &csi.TopologyRequirement{Preferred: []*csi.Topology{{Segments: map[string]string{
				utils.NodeRegionLabel: "us-south-test",
				utils.NodeZoneLabel:   "testzone",
			},
			},
			},
			},
			expectedOutput: map[string]string{utils.NodeRegionLabel: "us-south-test",
				utils.NodeZoneLabel: "testzone",
			},
			expectedError: nil,
		},
		{
			testCaseName:    "Nil pick target for topology",
			requestTopology: &csi.TopologyRequirement{Preferred: []*csi.Topology{}},
			expectedOutput:  nil,
			expectedError:   fmt.Errorf("could not get zones from preferred topology: %v", fmt.Errorf("preferred topologies specified but no segments")),
		},
	}

	for _, testcase := range testCases {
		t.Run(testcase.testCaseName, func(t *testing.T) {
			actualCtlPubVol, err := pickTargetTopologyParams(testcase.requestTopology)
			if testcase.expectedError == nil {
				assert.Equal(t, testcase.expectedOutput, actualCtlPubVol)
			} else {
				assert.Equal(t, testcase.expectedError, err)
			}
		})
	}
}

func TestGetPrefedTopologyParams(t *testing.T) {
	testCases := []struct {
		testCaseName    string
		requestTopology []*csi.Topology
		expectedOutput  map[string]string
		expectedError   error
	}{
		{
			testCaseName: "Valid preferred topology params",
			requestTopology: []*csi.Topology{{Segments: map[string]string{
				utils.NodeRegionLabel: "us-south-test",
				utils.NodeZoneLabel:   "testzone",
			},
			},
			},
			expectedOutput: map[string]string{utils.NodeRegionLabel: "us-south-test",
				utils.NodeZoneLabel: "testzone",
			},
			expectedError: nil,
		},
		{
			testCaseName:    "With nil preferred topology params",
			requestTopology: []*csi.Topology{},
			expectedOutput:  nil,
			expectedError:   fmt.Errorf("preferred topologies specified but no segments"),
		},
	}

	for _, testcase := range testCases {
		t.Run(testcase.testCaseName, func(t *testing.T) {
			actualCtlPubVol, err := getPrefedTopologyParams(testcase.requestTopology)
			if testcase.expectedError == nil {
				assert.Equal(t, testcase.expectedOutput, actualCtlPubVol)
			} else {
				assert.Equal(t, testcase.expectedError, err)
			}
		})
	}
}

func TestGetResourceGroup(t *testing.T) {
	testCases := []struct {
		description    string
		snapShotParams map[string]string
		expectedRG     string
		expectedStatus bool
	}{
		{
			description: "Valid resource group passed to snapshot params",
			snapShotParams: map[string]string{
				ResourceGroup: "123r2423",
			},
			expectedRG:     "123r2423",
			expectedStatus: true,
		},
		{
			description: "empty resource group passed to snapshot params",
			snapShotParams: map[string]string{
				ResourceGroup: "",
			},
			expectedRG:     "10000000",
			expectedStatus: true,
		},
		{
			description: "empty space resource group passed to snapshot params",
			snapShotParams: map[string]string{
				ResourceGroup: "   ",
			},
			expectedRG:     "10000000",
			expectedStatus: true,
		},
		{
			description:    "no resource group passed to snapshot params",
			snapShotParams: nil,
			expectedRG:     "10000000",
			expectedStatus: true,
		},
	}

	// Set up
	// Creating test logger
	logger, teardown := cloudProvider.GetTestLogger(t)
	defer teardown()

	testConfig := &config.Config{
		Server: &config.ServerConfig{
			DebugTrace: true,
		},
		VPC: &config.VPCProviderConfig{
			Enabled:              true,
			VPCBlockProviderName: "vpc-classic",
			EndpointURL:          "TestEndpointURL",
			VPCTimeout:           "30s",
			MaxRetryAttempt:      5,
			MaxRetryGap:          10,
			APIVersion:           "TestAPIVersion",
			G2ResourceGroupID:    "10000000",
		},
		IKS: &config.IKSConfig{
			Enabled:              true,
			IKSBlockProviderName: "iks-block",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.description, func(t *testing.T) {
			RG := getResourceGroup(logger, tc.snapShotParams, testConfig)

			assert.Equal(t, tc.expectedRG, RG)
		})
	}
}
func TestGetMaxDelaySnapshotCreate(t *testing.T) {
	logger, teardown := cloudProvider.GetTestLogger(t)
	defer teardown()

	testCases := []struct {
		name          string
		envValue      string
		setEnv        bool
		expectedValue int
	}{
		{
			name:          "Empty env var returns default",
			setEnv:        false,
			expectedValue: DEFAULT_SNAPSHOT_CREATE_DELAY,
		},
		{
			name:          "Valid integer within bounds",
			envValue:      "500",
			setEnv:        true,
			expectedValue: 500,
		},
		{
			name:          "Integer exceeding max returns max",
			envValue:      "1000",
			setEnv:        true,
			expectedValue: MAX_SNAPSHOT_CREATE_DELAY,
		},
		{
			name:          "Non-integer string returns default",
			envValue:      "not-a-number",
			setEnv:        true,
			expectedValue: DEFAULT_SNAPSHOT_CREATE_DELAY,
		},
		{
			name:          "Integer equal to max is accepted",
			envValue:      "900",
			setEnv:        true,
			expectedValue: MAX_SNAPSHOT_CREATE_DELAY,
		},
		{
			name:          "Integer equal to default is accepted",
			envValue:      "300",
			setEnv:        true,
			expectedValue: DEFAULT_SNAPSHOT_CREATE_DELAY,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.setEnv {
				t.Setenv("CUSTOM_SNAPSHOT_CREATE_DELAY", tc.envValue)
			} else {
				t.Setenv("CUSTOM_SNAPSHOT_CREATE_DELAY", "")
			}
			result := getMaxDelaySnapshotCreate(logger)
			assert.Equal(t, tc.expectedValue, result)
		})
	}
}

func TestGetAccountID(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "CRN-style input returns second token after slash",
			input:    "a/c468d8642937fecd8a0860fe0f379bf9",
			expected: "c468d8642937fecd8a0860fe0f379bf9",
		},
		{
			name:     "Multiple slashes - returns second token",
			input:    "crn:v1:bluemix:public:is:us-south:a/abc123::snapshot:snap-001",
			expected: "abc123::snapshot:snap-001",
		},
		{
			name:     "No slash - returns empty string",
			input:    "noslashstring",
			expected: "",
		},
		{
			name:     "Empty string - returns empty string",
			input:    "",
			expected: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := getAccountID(tc.input)
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestGetModifyVolumeParameters(t *testing.T) {
	testCases := []struct {
		name      string
		params    map[string]string
		expReq    *provider.ModifyVolumeRequest
		expErrMsg string
	}{
		{
			name:   "iops only",
			params: map[string]string{IOPS: "3000"},
			expReq: &provider.ModifyVolumeRequest{VolumeID: "vol-1", VolumePerformance: provider.VolumePerformance{Iops: 3000}},
		},
		{
			name:   "throughput only",
			params: map[string]string{Throughput: "2000"},
			expReq: &provider.ModifyVolumeRequest{VolumeID: "vol-1", VolumePerformance: provider.VolumePerformance{Bandwidth: 2000}},
		},
		{
			name:      "bandwidth rejected as unsupported parameter",
			params:    map[string]string{"bandwidth": "2000"},
			expErrMsg: "bandwidth",
		},
		{
			name:   "iops and throughput with whitespace",
			params: map[string]string{IOPS: " 4000 ", Throughput: " 2500 "},
			expReq: &provider.ModifyVolumeRequest{VolumeID: "vol-1", VolumePerformance: provider.VolumePerformance{Iops: 4000, Bandwidth: 2500}},
		},
		{
			name:      "unsupported parameter",
			params:    map[string]string{"unknown": "1"},
			expErrMsg: "unknown",
		},
		{
			name:      "non-numeric iops",
			params:    map[string]string{IOPS: "abc"},
			expErrMsg: "invalid value",
		},
		{
			name:      "non-numeric throughput",
			params:    map[string]string{Throughput: "abc"},
			expErrMsg: "invalid value",
		},
		{
			name:      "zero iops",
			params:    map[string]string{IOPS: "0"},
			expErrMsg: "must be greater than 0",
		},
		{
			name:      "negative throughput",
			params:    map[string]string{Throughput: "-5"},
			expErrMsg: "must be greater than 0",
		},
		{
			name:      "throughput overflows int32",
			params:    map[string]string{Throughput: "99999999999"},
			expErrMsg: "invalid value",
		},
		{
			name:      "empty values",
			params:    map[string]string{IOPS: "  ", Throughput: ""},
			expErrMsg: "must contain at least parameter",
		},
	}

	logger, teardown := cloudProvider.GetTestLogger(t)
	defer teardown()

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := getModifyVolumeParameters(logger, "vol-1", SDPProfile, tc.params)
			if tc.expErrMsg != "" {
				assert.Nil(t, req)
				if assert.Error(t, err) {
					assert.Contains(t, err.Error(), tc.expErrMsg)
				}
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tc.expReq, req)
		})
	}
}

func TestValidateVACParams(t *testing.T) {
	testCases := []struct {
		name      string
		profile   string
		params    map[string]string
		expErrMsg string
	}{
		{name: "sdp iops and throughput", profile: SDPProfile, params: map[string]string{IOPS: "3000", Throughput: "1000"}},
		{name: "sdp bandwidth rejected", profile: SDPProfile, params: map[string]string{"bandwidth": "1000"}, expErrMsg: "parameter 'bandwidth' is not supported"},
		{name: "custom profile rejected", profile: CustomProfile, params: map[string]string{IOPS: "3000"}, expErrMsg: "supported only for sdp profile"},
		{name: "tier profile rejected", profile: "5iops-tier", params: map[string]string{IOPS: "3000"}, expErrMsg: "supported only for sdp profile"},
		{name: "empty profile rejected", profile: "", params: map[string]string{IOPS: "3000"}, expErrMsg: "supported only for sdp profile"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateVACParams(tc.profile, tc.params)
			if tc.expErrMsg == "" {
				assert.NoError(t, err)
				return
			}
			if assert.Error(t, err) {
				assert.Contains(t, err.Error(), tc.expErrMsg)
			}
		})
	}
}
