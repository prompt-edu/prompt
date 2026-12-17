package privacy

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUploadHostsFollowCorePresigning(t *testing.T) {
	tests := []struct {
		name     string
		public   string
		internal string
		want     []string
	}{
		{name: "both endpoints", public: "https://s3.prompt.example.org", internal: "http://seaweedfs-s3:8333", want: []string{"s3.prompt.example.org", "seaweedfs-s3"}},
		{name: "internal endpoint only", internal: "http://seaweedfs-s3:8333", want: []string{"seaweedfs-s3"}},
		{name: "the same host twice", public: "https://s3.example.org", internal: "https://s3.example.org:9000", want: []string{"s3.example.org"}},
		{name: "nothing set keeps every host allowed", want: []string{}},
		{name: "unparseable endpoint is skipped", internal: "://broken", want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("S3_PUBLIC_ENDPOINT", tt.public)
			t.Setenv("S3_ENDPOINT", tt.internal)
			assert.Equal(t, tt.want, uploadHosts())
		})
	}
}
