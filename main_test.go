package main

import (
	"context"
	"errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

type mockEC2Client struct {
	output *ec2.DescribeImagesOutput
	err    error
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
					Images: []types.Image{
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
					Images: []types.Image{},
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
