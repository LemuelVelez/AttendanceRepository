package controller

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type repositorySchoolYear struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Semester string `json:"semester"`
	StartsAt string `json:"starts_at"`
	EndsAt   string `json:"ends_at"`
	IsActive bool   `json:"is_active"`
}

// SchoolYears exposes only the calendar metadata needed by the public repository
// filter. The shared integration credential is never sent to the browser.
func (r *RepositoryController) SchoolYears(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	base := strings.TrimRight(strings.TrimSpace(r.cfg.PenalyzeBackendURL), "/")
	base = strings.TrimSuffix(base, "/api")
	endpoint, err := url.Parse(base)
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" || r.cfg.PenalyzeIntegrationKey == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Penalyze school year integration is not configured"})
		return
	}

	request, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, base+"/api/repository-sync/school-years", nil)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Unable to load school years from Penalyze"})
		return
	}
	request.Header.Set("X-Integration-Key", r.cfg.PenalyzeIntegrationKey)
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	response, err := client.Do(request)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Unable to load school years from Penalyze"})
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Penalyze school year integration returned an error"})
		return
	}

	const maxCalendarBytes = 1024 * 1024
	body, err := io.ReadAll(io.LimitReader(response.Body, maxCalendarBytes+1))
	var payload struct {
		Data []repositorySchoolYear `json:"data"`
	}
	if err != nil || len(body) > maxCalendarBytes || json.Unmarshal(body, &payload) != nil || payload.Data == nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Penalyze returned invalid school year data"})
		return
	}
	for _, period := range payload.Data {
		_, startErr := time.Parse("2006-01-02", period.StartsAt)
		_, endErr := time.Parse("2006-01-02", period.EndsAt)
		if period.ID == "" || period.Name == "" || (period.Semester != "first_semester" && period.Semester != "second_semester") || startErr != nil || endErr != nil || period.StartsAt > period.EndsAt {
			c.JSON(http.StatusBadGateway, gin.H{"error": "Penalyze returned invalid school year data"})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"schoolYears": payload.Data})
}
