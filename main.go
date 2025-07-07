package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"log"
)

type GetParametersByPathApi interface {
	GetParametersByPath(ctx context.Context, params *ssm.GetParametersByPathInput, optFns ...func(*ssm.Options)) (*ssm.GetParametersByPathOutput, error)
}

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

	ssmMap, err := getParametersByPath(ssmClient, *path)
	if err != nil {
		log.Fatal(err.Error())
	}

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

func getParametersByPath(api GetParametersByPathApi, path string) (map[string]string, error) {
	input := &ssm.GetParametersByPathInput{
		Path:      &path,
		Recursive: aws.Bool(true),
	}
	paginator := ssm.NewGetParametersByPathPaginator(api, input)

	ssmMap := make(map[string]string)

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(context.Background())
		if err != nil {
			log.Printf("failed to get next page, %v", err)
			return nil, errors.New("failed to get next page")
		}

		for _, param := range page.Parameters {
			if *param.DataType == "aws:ec2:image" {
				ssmMap[*param.Name] = *param.Value
			}
		}
	}

	return ssmMap, nil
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
