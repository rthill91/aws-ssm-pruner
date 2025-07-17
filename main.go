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
	"sync"
)

type DeleteParametersApi interface {
	DeleteParameters(ctx context.Context, params *ssm.DeleteParametersInput, optFns ...func(*ssm.Options)) (*ssm.DeleteParametersOutput, error)
}

type GetParametersByPathApi interface {
	GetParametersByPath(ctx context.Context, params *ssm.GetParametersByPathInput, optFns ...func(*ssm.Options)) (*ssm.GetParametersByPathOutput, error)
}

type DescribeImagesAPI interface {
	DescribeImages(ctx context.Context, params *ec2.DescribeImagesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeImagesOutput, error)
}

type DescribeRegionsAPI interface {
	DescribeRegions(ctx context.Context, params *ec2.DescribeRegionsInput, optFns ...func(*ec2.Options)) (*ec2.DescribeRegionsOutput, error)
}

func main() {
	path := flag.String("path", "/", "The SSM path to query")
	dryRun := flag.Bool("dry-run", false, "Do not delete any parameters")
	flag.Parse()

	ctx := context.Background()
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatalf("unable to load SDK config, %v", err)
	}

	ec2Client := ec2.NewFromConfig(cfg)
	regions, err := getAllRegions(ec2Client)
	if err != nil {
		log.Fatalf("unable to get AWS regions, %v", err)
	}

	var wg sync.WaitGroup
	for _, r := range regions {
		wg.Add(1)
		go deleteParametersForRegion(&wg, r, *path, *dryRun)
	}
	wg.Wait()
}

func deleteParametersForRegion(wg *sync.WaitGroup, region string, path string, dryRun bool) {
	defer wg.Done()
	ctx := context.Background()
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		log.Fatalf("unable to load SDK config, %v", err)
	}

	ssmClient := ssm.NewFromConfig(cfg)
	ec2Client := ec2.NewFromConfig(cfg)

	ssmMap, err := getParametersByPath(ssmClient, path)
	if err != nil {
		log.Fatal(err.Error())
	}

	fmt.Printf("found %d parameters in %s\n", len(ssmMap), region)

	invalidAmiCount := 0
	var invalidParameters []string
	for key, amiId := range ssmMap {
		if !verifyImageExists(ec2Client, amiId) {
			fmt.Printf("SSM Parameter \"%s\" in \"%s\" points to AMI ID (%s) which does not exist and we can delete", key, region, amiId)
			invalidAmiCount++
			invalidParameters = append(invalidParameters, key)
		}
	}
	fmt.Printf("found %d invalid AMI IDs in \"%s\"\n", invalidAmiCount, region)
	if !dryRun {
		//deleteParameters(ssmClient, invalidParameters)
	} else {
		fmt.Printf("dry run: would have deleted %d parameters\n", len(invalidParameters))
	}
}

func deleteParameters(api DeleteParametersApi, ssmPaths []string) {
	input := &ssm.DeleteParametersInput{
		Names: ssmPaths,
	}
	_, err := api.DeleteParameters(context.Background(), input)
	if err != nil {
		return
	}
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

func getAllRegions(api DescribeRegionsAPI) ([]string, error) {
	input := &ec2.DescribeRegionsInput{
		AllRegions: aws.Bool(false), // Only get enabled regions
	}
	result, err := api.DescribeRegions(context.Background(), input)
	if err != nil {
		return nil, fmt.Errorf("error fetching AWS regions: %w", err)
	}

	regions := make([]string, 0, len(result.Regions))
	for _, region := range result.Regions {
		if region.RegionName != nil {
			regions = append(regions, *region.RegionName)
		}
	}

	return regions, nil
}
