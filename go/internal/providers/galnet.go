package providers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sync"
	"time"
)

const galnetEndpoint = "https://cms.zaonce.net/en-GB/jsonapi/node/galnet_article?sort=-published_at&page%5Boffset%5D=0&page%5Blimit%5D=24"

type GalnetArticle struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Date    string `json:"date"`
	Image   string `json:"image,omitempty"`
	Link    string `json:"link,omitempty"`
}

type galnetCache struct {
	sync.Mutex
	articles       []GalnetArticle
	fetched, tried time.Time
}

var galnetToken = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

// Galnet reads the same fixed public feed as the original dashboard. It uses
// the existing provider HTTP client and sends no account context.
func (m *Manager) Galnet(ctx context.Context, refresh bool) ([]GalnetArticle, error) {
	cache := &m.galnet
	cache.Lock()
	defer cache.Unlock()
	now := m.opts.Now()
	if cache.articles != nil && ((!refresh && now.Sub(cache.fetched) < 15*time.Minute) || now.Sub(cache.tried) < 15*time.Second) {
		return cache.articles, nil
	}
	if now.Sub(cache.tried) < 15*time.Second {
		return nil, errors.New("Galnet temporarily unavailable")
	}
	cache.tried = now
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	raw, status, err := m.request(ctx, http.MethodGet, galnetEndpoint, "", nil, "")
	if err != nil || status != http.StatusOK {
		return nil, errors.New("Galnet temporarily unavailable")
	}
	articles, err := decodeGalnet(raw)
	if err != nil {
		return nil, err
	}
	cache.articles, cache.fetched = articles, now
	return articles, nil
}

func decodeGalnet(raw []byte) ([]GalnetArticle, error) {
	var reply struct {
		Data []struct {
			ID         string
			Type       string
			Attributes struct {
				Title string
				Body  struct{ Value string }
				Date  string `json:"field_galnet_date"`
				GUID  string `json:"field_galnet_guid"`
				Image string `json:"field_galnet_image"`
			}
		}
	}
	if json.Unmarshal(raw, &reply) != nil || reply.Data == nil || len(reply.Data) > 24 {
		return nil, errors.New("Invalid Galnet feed")
	}
	out := make([]GalnetArticle, 0, len(reply.Data))
	for _, item := range reply.Data {
		a := item.Attributes
		if item.Type != "node--galnet_article" || !galnetToken.MatchString(item.ID) || a.Title == "" || len(a.Title) > 512 || len(a.Body.Value) > 48<<10 || len(a.Date) > 64 {
			continue
		}
		row := GalnetArticle{ID: item.ID, Title: a.Title, Content: a.Body.Value, Date: a.Date}
		if galnetToken.MatchString(a.GUID) {
			row.Link = "https://community.elitedangerous.com/galnet/uid/" + a.GUID
		}
		if galnetToken.MatchString(a.Image) {
			row.Image = "https://hosting.zaonce.net/elite-dangerous/galnet/" + a.Image + ".png"
		}
		out = append(out, row)
	}
	if len(reply.Data) > 0 && len(out) == 0 {
		return nil, errors.New("Galnet feed contains no valid articles")
	}
	return out, nil
}
