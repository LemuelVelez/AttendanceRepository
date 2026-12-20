package controller

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"attendance-repository/config"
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

func fetchPenalyzeSchoolYears(ctx context.Context, cfg config.Config) ([]repositorySchoolYear, int, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.PenalyzeBackendURL), "/")
	base = strings.TrimSuffix(base, "/api")
	endpoint, err := url.Parse(base)
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" || cfg.PenalyzeIntegrationKey == "" {
		return nil, http.StatusServiceUnavailable, errors.New("Penalyze school year integration is not configured")
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/repository-sync/school-years", nil)
	if err != nil {
		return nil, http.StatusBadGateway, errors.New("Unable to load school years from Penalyze")
	}
	request.Header.Set("X-Integration-Key", cfg.PenalyzeIntegrationKey)
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, http.StatusBadGateway, errors.New("Unable to load school years from Penalyze")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, http.StatusBadGateway, errors.New("Penalyze school year integration returned an error")
	}

	const maxCalendarBytes = 1024 * 1024
	body, err := io.ReadAll(io.LimitReader(response.Body, maxCalendarBytes+1))
	var payload struct {
		Data []repositorySchoolYear `json:"data"`
	}
	if err != nil || len(body) > maxCalendarBytes || json.Unmarshal(body, &payload) != nil || payload.Data == nil {
		return nil, http.StatusBadGateway, errors.New("Penalyze returned invalid school year data")
	}
	for _, period := range payload.Data {
		_, startErr := time.Parse("2006-01-02", period.StartsAt)
		_, endErr := time.Parse("2006-01-02", period.EndsAt)
		if period.ID == "" || period.Name == "" || (period.Semester != "first_semester" && period.Semester != "second_semester") || startErr != nil || endErr != nil || period.StartsAt > period.EndsAt {
			return nil, http.StatusBadGateway, errors.New("Penalyze returned invalid school year data")
		}
	}
	return payload.Data, http.StatusOK, nil
}

// SchoolYears exposes only the calendar metadata needed by the public repository
// filter. The shared integration credential is never sent to the browser.
func (r *RepositoryController) SchoolYears(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	periods, status, err := fetchPenalyzeSchoolYears(c.Request.Context(), r.cfg)
	if err != nil {
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"schoolYears": periods})
}

func (s *ScannerSyncController) SchoolYears(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	periods, status, err := fetchPenalyzeSchoolYears(c.Request.Context(), s.cfg)
	if err != nil {
		scannerError(c, status, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"schoolYears": periods})
}
