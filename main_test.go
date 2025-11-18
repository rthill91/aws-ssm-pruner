package main

import (
	"context"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	ec2Types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	ssmTypes "github.com/aws/aws-sdk-go-v2/service/ssm/types"

	"github.com/aws/aws-sdk-go-v2/service/ec2"
)

type mockDescribeRegionsAPI struct {
	output *ec2.DescribeRegionsOutput
	err    error
}

func (m mockDescribeRegionsAPI) DescribeRegions(ctx context.Context, params *ec2.DescribeRegionsInput, optFns ...func(*ec2.Options)) (*ec2.DescribeRegionsOutput, error) {
	return m.output, m.err
}

type mockGetParametersByPathAPI struct {
	output map[string]string
	err    error
}

func (m mockGetParametersByPathAPI) GetParametersByPath(ctx context.Context, params *ssm.GetParametersByPathInput, optFns ...func(*ssm.Options)) (*ssm.GetParametersByPathOutput, error) {
	if m.err != nil {
		return nil, m.err
	}
	result := &ssm.GetParametersByPathOutput{
		Parameters: []ssmTypes.Parameter{},
	}
	for k, v := range m.output {
		var dataType *string
		if strings.Contains(k, "nonimage") {
			dataType = aws.String("other")
		} else {
			dataType = aws.String("aws:ec2:image")
		}
		result.Parameters = append(result.Parameters, ssmTypes.Parameter{
			Name:     aws.String(k),
			Value:    aws.String(v),
			DataType: dataType,
		})
	}
	return result, nil
}

type mockDescribeImagesAPI struct {
	output map[string]bool
	err    error
}

func (m mockDescribeImagesAPI) DescribeImages(ctx context.Context, params *ec2.DescribeImagesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeImagesOutput, error) {
	if m.err != nil {
		return nil, m.err
	}

	result := &ec2.DescribeImagesOutput{
		Images: []ec2Types.Image{},
	}
	for _, amiId := range params.ImageIds {
		if m.output[amiId] {
			result.Images = append(result.Images, ec2Types.Image{
				ImageId: aws.String(amiId),
			})
		}
	}
	return result, nil
}

type mockDeleteParametersAPI struct {
	callCount int
	err       error
}

func (m *mockDeleteParametersAPI) DeleteParameters(ctx context.Context, params *ssm.DeleteParametersInput, optFns ...func(*ssm.Options)) (*ssm.DeleteParametersOutput, error) {
	m.callCount += len(params.Names)
	return &ssm.DeleteParametersOutput{}, m.err
}

func TestGetAllRegions(t *testing.T) {
	tests := []struct {
		name     string
		api      DescribeRegionsAPI
		expected []string
		wantErr  bool
	}{
		{
			name: "single region",
			api: mockDescribeRegionsAPI{
				output: &ec2.DescribeRegionsOutput{
					Regions: []ec2Types.Region{
						{RegionName: aws.String("us-east-1")},
					},
				},
				err: nil,
			},
			expected: []string{"us-east-1"},
			wantErr:  false,
		},
		{
			name: "multiple regions",
			api: mockDescribeRegionsAPI{
				output: &ec2.DescribeRegionsOutput{
					Regions: []ec2Types.Region{
						{RegionName: aws.String("us-east-1")},
						{RegionName: aws.String("us-west-2")},
						{RegionName: aws.String("eu-west-1")},
					},
				},
				err: nil,
			},
			expected: []string{"us-east-1", "us-west-2", "eu-west-1"},
			wantErr:  false,
		},
		{
			name: "no regions",
			api: mockDescribeRegionsAPI{
				output: &ec2.DescribeRegionsOutput{
					Regions: []ec2Types.Region{},
				},
				err: nil,
			},
			expected: []string{},
			wantErr:  false,
		},
		{
			name: "nil region name",
			api: mockDescribeRegionsAPI{
				output: &ec2.DescribeRegionsOutput{
					Regions: []ec2Types.Region{
						{RegionName: nil},
						{RegionName: aws.String("us-east-1")},
					},
				},
				err: nil,
			},
			expected: []string{"us-east-1"},
			wantErr:  false,
		},
		{
			name: "error fetching regions",
			api: mockDescribeRegionsAPI{
				output: nil,
				err:    errors.New("some error"),
			},
			expected: nil,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			regions, err := getAllRegions(tt.api)
			if (err != nil) != tt.wantErr {
				t.Errorf("getAllRegions() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if len(regions) != len(tt.expected) {
				t.Errorf("getAllRegions() got = %v, want %v", regions, tt.expected)
				return
			}
			for i, region := range regions {
				if region != tt.expected[i] {
					t.Errorf("getAllRegions()[%d] got = %v, want %v", i, region, tt.expected[i])
				}
			}
		})
	}
}

func TestGetParametersForRegion(t *testing.T) {
	tests := []struct {
		name     string
		api      GetParametersByPathApi
		region   string
		path     string
		expected map[string]string
		wantErr  bool
	}{
		{
			name: "valid parameters",
			api: mockGetParametersByPathAPI{
				output: map[string]string{
					"/prod/app/key1": "value1",
					"/prod/app/key2": "value2",
				},
				err: nil,
			},
			region:   "us-east-1",
			path:     "/prod/app/",
			expected: map[string]string{"/prod/app/key1": "value1", "/prod/app/key2": "value2"},
			wantErr:  false,
		},
		{
			name: "no parameters",
			api: mockGetParametersByPathAPI{
				output: map[string]string{},
				err:    nil,
			},
			region:   "us-east-1",
			path:     "/prod/app/",
			expected: map[string]string{},
			wantErr:  false,
		},
		{
			name: "error fetching parameters",
			api: mockGetParametersByPathAPI{
				output: nil,
				err:    errors.New("foo"),
			},
			region:   "us-east-1",
			path:     "/prod/app/",
			expected: nil,
			wantErr:  true,
		},
		{
			name: "region with partial parameters",
			api: mockGetParametersByPathAPI{
				output: map[string]string{
					"/prod/app/key1": "value1",
					"/prod/app/key2": "",
				},
				err: nil,
			},
			region:   "us-east-1",
			path:     "/prod/app/",
			expected: map[string]string{"/prod/app/key1": "value1", "/prod/app/key2": ""},
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := getParametersForRegion(tt.api, tt.region, tt.path)

			if tt.wantErr && err == nil {
				t.Errorf("getParametersForRegion() expected error but got result: %v", result)
				return
			}

			// Compare the results
			if len(result) != len(tt.expected) {
				t.Errorf("getParametersForRegion() result length = %v, expected length = %v", len(result), len(tt.expected))
				return
			}
			for key, value := range tt.expected {
				if result[key] != value {
					t.Errorf("getParametersForRegion() key = %v, got value = %v, expected value = %v", key, result[key], value)
				}
			}
		})
	}
}

func TestGetMissingImagePaths(t *testing.T) {
	tests := []struct {
		name      string
		ec2Client DescribeImagesAPI
		ssmMap    map[string]string
		expected  []string
	}{
		{
			name: "all AMI IDs valid",
			ec2Client: mockDescribeImagesAPI{
				output: map[string]bool{
					"ami-123": true,
					"ami-456": true,
				},
			},
			ssmMap: map[string]string{
				"param1": "ami-123",
				"param2": "ami-456",
			},
			expected: []string{},
		},
		{
			name: "all AMI IDs invalid",
			ec2Client: mockDescribeImagesAPI{
				output: map[string]bool{
					"ami-123": false,
					"ami-456": false,
				},
			},
			ssmMap: map[string]string{
				"param1": "ami-123",
				"param2": "ami-456",
			},
			expected: []string{"param1", "param2"},
		},
		{
			name: "some AMI IDs invalid",
			ec2Client: mockDescribeImagesAPI{
				output: map[string]bool{
					"ami-123": true,
					"ami-456": false,
				},
			},
			ssmMap: map[string]string{
				"param1": "ami-123",
				"param2": "ami-456",
			},
			expected: []string{"param2"},
		},
		{
			name:      "empty SSM map",
			ec2Client: mockDescribeImagesAPI{output: map[string]bool{}},
			ssmMap:    map[string]string{},
			expected:  []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getMissingImagePaths(tt.ec2Client, "us-east-1", tt.ssmMap)

			if len(result) != len(tt.expected) {
				t.Errorf("getMissingImagePaths() got = %v, expected = %v", result, tt.expected)
			}

			for _, param := range tt.expected {
				found := false
				for _, res := range result {
					if res == param {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("getMissingImagePaths() missing expected SSM parameter: %v", param)
				}
			}
		})
	}
}

func TestGetParametersByPath(t *testing.T) {
	tests := []struct {
		name     string
		api      GetParametersByPathApi
		path     string
		expected map[string]string
		wantErr  bool
	}{
		{
			name: "valid parameters with image data type",
			api: mockGetParametersByPathAPI{
				output: map[string]string{
					"/example/path/param1": "value1",
					"/example/path/param2": "value2",
				},
				err: nil,
			},
			path:     "/example/path/",
			expected: map[string]string{"/example/path/param1": "value1", "/example/path/param2": "value2"},
			wantErr:  false,
		},
		{
			name: "error while fetching parameters",
			api: mockGetParametersByPathAPI{
				output: nil,
				err:    errors.New("failed to fetch parameters"),
			},
			path:     "/example/error/",
			expected: nil,
			wantErr:  true,
		},
		{
			name: "empty path with no results",
			api: mockGetParametersByPathAPI{
				output: map[string]string{},
				err:    nil,
			},
			path:     "/empty/path/",
			expected: map[string]string{},
			wantErr:  false,
		},
		{
			name: "non-image data type excluded",
			api: mockGetParametersByPathAPI{
				output: map[string]string{
					"/example/path/nonimage": "value",
				},
				err: nil,
			},
			path:     "/example/path/",
			expected: map[string]string{},
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := getParametersByPath(tt.api, tt.path)

			if (err != nil) != tt.wantErr {
				t.Errorf("getParametersByPath() error = %v, wantErr = %v", err, tt.wantErr)
				return
			}

			if len(result) != len(tt.expected) {
				t.Errorf("getParametersByPath() result length = %v, expected length = %v", len(result), len(tt.expected))
				return
			}

			for key, expectedValue := range tt.expected {
				if result[key] != expectedValue {
					t.Errorf("getParametersByPath() key = %v, result value = %v, expected value = %v", key, result[key], expectedValue)
				}
			}
		})
	}
}

func TestVerifyImageExists(t *testing.T) {
	tests := []struct {
		name     string
		api      DescribeImagesAPI
		imageID  string
		expected bool
	}{
		{
			name: "image exists",
			api: mockDescribeImagesAPI{
				output: map[string]bool{
					"ami-12345": true,
				},
				err: nil,
			},
			imageID:  "ami-12345",
			expected: true,
		},
		{
			name: "image does not exist",
			api: mockDescribeImagesAPI{
				output: map[string]bool{
					"ami-12345": false,
				},
				err: nil,
			},
			imageID:  "ami-12345",
			expected: false,
		},
		{
			name: "error fetching image",
			api: mockDescribeImagesAPI{
				output: nil,
				err:    errors.New("fetch error"),
			},
			imageID:  "ami-12345",
			expected: false,
		},
		{
			name: "empty image ID",
			api: mockDescribeImagesAPI{
				output: nil,
				err:    nil,
			},
			imageID:  "",
			expected: false,
		},
		{
			name: "invalid image ID format",
			api: mockDescribeImagesAPI{
				output: nil,
				err:    nil,
			},
			imageID:  "invalid-id",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := verifyImageExists(tt.api, tt.imageID)
			if result != tt.expected {
				t.Errorf("verifyImageExists() = %v, expected %v", result, tt.expected)
			}
		})
	}
}

func TestDeleteParameters(t *testing.T) {
	tests := []struct {
		name     string
		dryRun   bool
		api      DeleteParametersApi
		ssmPaths []string
	}{
		{
			name:   "successful deletion",
			dryRun: false,
			api: &mockDeleteParametersAPI{
				err: nil,
			},
			ssmPaths: []string{"/path/param1", "/path/param2"},
		},
		{
			name:   "dry run - no deletion",
			dryRun: true,
			api: &mockDeleteParametersAPI{
				err: nil,
			},
			ssmPaths: []string{"/path/param1", "/path/param2"},
		},
		{
			name:   "empty parameter list",
			dryRun: false,
			api: &mockDeleteParametersAPI{
				err: nil,
			},
			ssmPaths: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Capture the log output for dryRun check
			var logOutput strings.Builder
			log.SetOutput(&logOutput)

			deleteParameters(tt.api, tt.ssmPaths, tt.dryRun)

			if tt.dryRun {
				// If dryRun, ensure logs are as expected
				for _, path := range tt.ssmPaths {
					if !strings.Contains(logOutput.String(), path) {
						t.Errorf("deleteParameters() dryRun: missing log entry for %s", path)
					}
				}
			} else {
				// If not dryRun, ensure expected call count matches
				callCount := tt.api.(*mockDeleteParametersAPI).callCount
				expectedCallCount := len(tt.ssmPaths)
				result := callCount == expectedCallCount
				if !result {
					t.Errorf("deleteParameters() callCount = %v, expected %v", callCount, expectedCallCount)
				}
			}
		})
	}
}
