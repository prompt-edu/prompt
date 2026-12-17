package privacy

import (
	"net/url"
	"slices"

	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	log "github.com/sirupsen/logrus"
)

// uploadHosts are the hosts core presigns privacy export uploads for, so an export goes nowhere else.
// Core presigns with S3_PUBLIC_ENDPOINT, or S3_ENDPOINT when that is empty. Both hosts count, since
// core does not get both variables in every compose file.
// shortcut: every service carries this copy; move it into prompt-sdk with its next release.
func uploadHosts() []string {
	hosts := []string{}
	for _, key := range []string{"S3_PUBLIC_ENDPOINT", "S3_ENDPOINT"} {
		parsed, err := url.Parse(sdkUtils.GetEnv(key, ""))
		if err == nil && parsed.Hostname() != "" && !slices.Contains(hosts, parsed.Hostname()) {
			hosts = append(hosts, parsed.Hostname())
		}
	}
	if len(hosts) == 0 {
		// The SDK allows every host for an empty list, so a deployment without the S3 settings keeps its exports
		log.Warn("privacy: S3_PUBLIC_ENDPOINT and S3_ENDPOINT are not set, so exports may upload to any host")
	}
	return hosts
}
