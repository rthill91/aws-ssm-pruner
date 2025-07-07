package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"log"
)

type DescribeImagesAPI interface {
	DescribeImages(ctx context.Context, params *ec2.DescribeImagesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeImagesOutput, error)
}

func main() {
	path := flag.String("path", "/", "The SSM path to query")
	flag.Parse()

	ctx := context.Background()
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatalf("unable to load SDK config, %v", err)
	}

	ssmClient := ssm.NewFromConfig(cfg)
	ec2Client := ec2.NewFromConfig(cfg)

	ssmMap := getParametersByPath(ssmClient, *path)

	fmt.Printf("found %d parameters\n", len(ssmMap))

	invalidAmiCount := 0
	for key, amiId := range ssmMap {
		if !verifyImageExists(ec2Client, amiId) {
			log.Printf("SSM Parameter \"%s\" points to AMI ID (%s) which does not exist and we can delete", key, amiId)
			invalidAmiCount++
		}
	}
	fmt.Printf("found %d invalid AMI IDs\n", invalidAmiCount)
}

func getParametersByPath(client *ssm.Client, path string) map[string]string {
	input := &ssm.GetParametersByPathInput{
		Path:      &path,
		Recursive: aws.Bool(true),
	}
	paginator := ssm.NewGetParametersByPathPaginator(client, input)

	ssmMap := make(map[string]string)

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(context.Background())
		if err != nil {
			log.Fatalf("failed to get next page, %v", err)
		}

		for _, param := range page.Parameters {
			if *param.DataType == "aws:ec2:image" {
				ssmMap[*param.Name] = *param.Value
			}
		}
	}

	return ssmMap
}

func verifyImageExists(api DescribeImagesAPI, id string) bool {
	input := &ec2.DescribeImagesInput{
		ImageIds: []string{id},
	}
	result, err := api.DescribeImages(context.Background(), input)
	if err != nil {
		log.Printf("error fetching image id (%s)\n\t%s", id, err)
		return false
	}
	if result.Images == nil || len(result.Images) == 0 {
		return false
	}
	return true
}
