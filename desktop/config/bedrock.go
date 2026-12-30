package config

import "github.com/stubbedev/lys/lib/jsontype"

// BedrockRegion is an AWS region that Amazon Bedrock answers in.
type BedrockRegion string

// BedrockRegions are the regions with an endpoint of Bedrock's runtime.
func BedrockRegions() []BedrockRegion {
	return []BedrockRegion{
		"us-east-1", "us-east-2", "us-west-2", "ca-central-1", "sa-east-1",
		"eu-central-1", "eu-central-2", "eu-north-1", "eu-south-1", "eu-south-2", "eu-west-1", "eu-west-2", "eu-west-3",
		"ap-northeast-1", "ap-northeast-2", "ap-northeast-3", "ap-south-1", "ap-south-2", "ap-southeast-1", "ap-southeast-2",
		"us-gov-east-1", "us-gov-west-1",
	}
}

// RuntimeURL is where the models of r are asked.
func (r BedrockRegion) RuntimeURL() string { return "https://bedrock-runtime." + string(r) + awsDomain }

// ControlURL is where the models of r are listed.
func (r BedrockRegion) ControlURL() string { return "https://bedrock." + string(r) + awsDomain }

const awsDomain = ".amazonaws.com"

func (BedrockRegion) configSchema(*schemaGen) Schema {
	return Schema{Type: jsontype.String, Enum: names(BedrockRegions()...)}
}
