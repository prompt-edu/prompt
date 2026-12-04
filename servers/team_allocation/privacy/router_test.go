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
		{name: "public endpoint wins", public: "https://s3.prompt.example.org", internal: "http://seaweedfs-s3:8333", want: []string{"s3.prompt.example.org"}},
		{name: "internal endpoint without a public one", internal: "http://seaweedfs-s3:8333", want: []string{"seaweedfs-s3"}},
		{name: "nothing set keeps every host allowed", want: nil},
		{name: "unparseable endpoint keeps every host allowed", internal: "://broken", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("S3_PUBLIC_ENDPOINT", tt.public)
			t.Setenv("S3_ENDPOINT", tt.internal)
			assert.Equal(t, tt.want, uploadHosts())
		})
	}
}
