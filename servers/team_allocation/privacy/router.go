package privacy

import (
	"net/url"

	"github.com/gin-gonic/gin"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	log "github.com/sirupsen/logrus"
)

func RegisterRoutes(routerGroup *gin.RouterGroup, service *TeamsPrivacyService) {
	promptTypes.RegisterPrivacyModule(routerGroup, service.DataExportHandler, service.DataDeletionHandler, uploadHosts())
}

// uploadHosts is the host core presigns export uploads for, so an export goes nowhere else. Core
// presigns with S3_PUBLIC_ENDPOINT, or S3_ENDPOINT when that is empty.
func uploadHosts() []string {
	endpoint := sdkUtils.GetEnv("S3_PUBLIC_ENDPOINT", "")
	if endpoint == "" {
		endpoint = sdkUtils.GetEnv("S3_ENDPOINT", "")
	}
	parsed, err := url.Parse(endpoint)
	if endpoint == "" || err != nil || parsed.Hostname() == "" {
		// shortcut: without the S3 settings every upload host stays allowed, so a deployment that does
		// not pass them yet keeps its exports; drop this fallback once every deployment sets them.
		log.Warn("privacy: S3_PUBLIC_ENDPOINT and S3_ENDPOINT are not set, so exports may upload to any host")
		return nil
	}
	return []string{parsed.Hostname()}
}
