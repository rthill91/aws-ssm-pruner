package main

import (
	"context"
	"errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	ssmTypes "github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2Types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

type mockEC2Client struct {
	output *ec2.DescribeImagesOutput
	err    error
}
type mockSSMClient struct {
	output  []*ssm.GetParametersByPathOutput
	err     error
	callIdx int
}

func (m *mockSSMClient) GetParametersByPath(ctx context.Context, params *ssm.GetParametersByPathInput, optFns ...func(*ssm.Options)) (*ssm.GetParametersByPathOutput, error) {
	if m.err != nil {
		return nil, m.err
	}
	if m.callIdx >= len(m.output) {
		return nil, errors.New("unexpected call")
	}
	res := m.output[m.callIdx]
	m.callIdx++
	return res, nil
}

func TestGetParametersByPath(t *testing.T) {
	tests := []struct {
		name      string
		client    *mockSSMClient
		path      string
		expected  map[string]string
		expectErr bool
	}{
		{
			name: "SinglePageResults",
			client: &mockSSMClient{
				output: []*ssm.GetParametersByPathOutput{
					{
						Parameters: []ssmTypes.Parameter{
							{Name: aws.String("/path/param1"), Value: aws.String("value1"), DataType: aws.String("aws:ec2:image")},
							{Name: aws.String("/path/param2"), Value: aws.String("value2"), DataType: aws.String("aws:ec2:image")},
						},
					},
				},
				err: nil,
			},
			path: "/path",
			expected: map[string]string{
				"/path/param1": "value1",
				"/path/param2": "value2",
			},
			expectErr: false,
		},
		{
			name: "APIError",
			client: &mockSSMClient{
				output: nil,
				err:    errors.New("API error"),
			},
			path:      "/error-path",
			expected:  nil,
			expectErr: true,
		},
		{
			name: "EmptyPath",
			client: &mockSSMClient{
				output: []*ssm.GetParametersByPathOutput{},
				err:    nil,
			},
			path:      "",
			expected:  map[string]string{},
			expectErr: false,
		},
		{
			name: "MixedParameters",
			client: &mockSSMClient{
				output: []*ssm.GetParametersByPathOutput{
					{
						Parameters: []ssmTypes.Parameter{
							{Name: aws.String("/mixed/param1"), Value: aws.String("value1"), DataType: aws.String("aws:ec2:image")},
							{Name: aws.String("/mixed/param2"), Value: aws.String("value2"), DataType: aws.String("String")},
						},
					},
				},
				err: nil,
			},
			path: "/mixed",
			expected: map[string]string{
				"/mixed/param1": "value1",
			},
			expectErr: false,
		},
		{
			name: "PaginatedResults",
			client: &mockSSMClient{
				output: []*ssm.GetParametersByPathOutput{
					{
						// This is the first page of results.
						// We must set NextToken to tell the paginator that there is more data.
						NextToken: aws.String("next-page-token"),
						Parameters: []ssmTypes.Parameter{
							{Name: aws.String("/page/param1"), Value: aws.String("value1"), DataType: aws.String("aws:ec2:image")},
						},
					},
					{
						// This is the second and final page.
						// NextToken is nil, so the paginator will stop after this page.
						Parameters: []ssmTypes.Parameter{
							{Name: aws.String("/page/param2"), Value: aws.String("value2"), DataType: aws.String("aws:ec2:image")},
						},
					},
				},
				err: nil,
			},
			path: "/page",
			expected: map[string]string{
				"/page/param1": "value1",
				"/page/param2": "value2",
			},
			expectErr: false,
		},
		{
			name: "NoPagesAvailable",
			client: &mockSSMClient{
				output: []*ssm.GetParametersByPathOutput{},
				err:    nil,
			},
			path:      "/nopages",
			expected:  map[string]string{},
			expectErr: false,
		},
		{
			name: "InvalidDataType",
			client: &mockSSMClient{
				output: []*ssm.GetParametersByPathOutput{
					{
						Parameters: []ssmTypes.Parameter{
							{Name: aws.String("/invalid/param1"), Value: aws.String("value1"), DataType: aws.String("String")},
						},
					},
				},
				err: nil,
			},
			path:      "/invalid",
			expected:  map[string]string{}, // Non "aws:ec2:image" DataType should be ignored
			expectErr: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil && !test.expectErr {
					t.Errorf("unexpected panic: %v", r)
				}
			}()
			result, err := getParametersByPath(test.client, test.path)
			if test.expectErr && err == nil {
				t.Errorf("expected an error but got none")
			}
			if !test.expectErr && !equalMaps(result, test.expected) {
				t.Errorf("expected %v, got %v", test.expected, result)
			}
		})
	}
}

func equalMaps(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, val := range a {
		if b[key] != val {
			return false
		}
	}
	return true
}
func (m *mockEC2Client) DescribeImages(ctx context.Context, params *ec2.DescribeImagesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeImagesOutput, error) {
	return m.output, m.err
}

func TestVerifyImageExists(t *testing.T) {
	tests := []struct {
		name     string
		client   *mockEC2Client
		imageID  string
		expected bool
	}{
		{
			name: "ImageExists",
			client: &mockEC2Client{
				output: &ec2.DescribeImagesOutput{
					Images: []ec2Types.Image{
						{ImageId: aws.String("ami-1234567890")},
					},
				},
				err: nil,
			},
			imageID:  "ami-1234567890",
			expected: true,
		},
		{
			name: "ImageDoesNotExist",
			client: &mockEC2Client{
				output: &ec2.DescribeImagesOutput{
					Images: []ec2Types.Image{},
				},
				err: nil,
			},
			imageID:  "ami-0987654321",
			expected: false,
		},
		{
			name: "NilImages",
			client: &mockEC2Client{
				output: &ec2.DescribeImagesOutput{
					Images: nil,
				},
				err: nil,
			},
			imageID:  "ami-1122334455",
			expected: false,
		},
		{
			name: "ErrorFromAPI",
			client: &mockEC2Client{
				output: nil,
				err:    errors.New("some AWS error"),
			},
			imageID:  "ami-5566778899",
			expected: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := verifyImageExists(test.client, test.imageID)
			if result != test.expected {
				t.Errorf("expected %v, got %v", test.expected, result)
			}
		})
	}
}
