package website

import (
	"fmt"
	"io"
	"net/http"

	"cnb.cool/hanyuxin/panel/internal/region"
)

// detectRegion uses the shared server-egress detector so Web engines, the app
// store, Docker, and database installation all make the same source decision.
func detectRegion() region.Result { return region.Detect() }

func classifyRegion(countryCode string) string { return region.Classify(countryCode) }

func httpGetBody(client *http.Client, url string) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<10))
}
