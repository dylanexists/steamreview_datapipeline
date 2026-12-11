package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	appID                    = 3722330 // Shift At Midnight
	negativePositivePageSize = 9
)

//go:embed templates/*.html static/*
var dashboardFiles embed.FS

var dashboardTemplate = template.Must(template.ParseFS(dashboardFiles, "templates/index.html"))

type config struct {
	SupabaseURL    string `json:"SUPABASE_URL"`
	SupabaseAPIKey string `json:"SUPABASE_SECRET_KEY"`
}

type summary struct {
	AppID       int       `json:"app_id"`
	Language    string    `json:"language"`
	ReviewCount int64     `json:"review_count"`
	FetchedAt   time.Time `json:"fetched_at"`
}

type reviewTagBadge struct {
	Name          string  `json:"name"`
	Sentiment     *string `json:"sentiment"`
	SentimentName string  `json:"-"`
	CSSClass      string  `json:"-"`
}

type negativePositiveReview struct {
	RecommendationID        string           `json:"recommendation_id"`
	ReviewText              string           `json:"review_text"`
	CreatedAt               *time.Time       `json:"created_at"`
	PlaytimeAtReviewMinutes *int             `json:"playtime_at_review_minutes"`
	Language                string           `json:"language"`
	PositiveTagCount        int              `json:"positive_tag_count"`
	NegativeTagCount        int              `json:"negative_tag_count"`
	Tags                    []reviewTagBadge `json:"tags"`
	CreatedAtLabel          string           `json:"-"`
	PlaytimeLabel           string           `json:"-"`
	PositiveTagCountLabel   string           `json:"-"`
}

type issueCombinationPair struct {
	TagAKey     string `json:"tag_a_key"`
	TagAName    string `json:"tag_a_name"`
	TagBKey     string `json:"tag_b_key"`
	TagBName    string `json:"tag_b_name"`
	ReviewCount int64  `json:"review_count"`
	CountLabel  string `json:"-"`
	BarWidth    int    `json:"-"`
}

type issueCombinationCell struct {
	Count      int64
	CountLabel string
	HeatClass  string
	Title      string
}

type issueCombinationRow struct {
	TagName string
	Cells   []issueCombinationCell
}

type tagOption struct {
	Key         string `json:"tag_key"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
	ReviewCount int64  `json:"-"`
}

type tagSentiment struct {
	Name        string
	CSSClass    string
	Count       string
	Raw         int64
	PercentText string
	Percent     int
}

type tagCoverageMetric struct {
	TaggedRaw        int64
	TotalRaw         int64
	TaggedCount      string
	TotalCount       string
	PercentText      string
	UnspecifiedRaw   int64
	UnspecifiedCount string
	Sentiments       []tagSentiment
}

type tagCoverage struct {
	Positive tagCoverageMetric
	Negative tagCoverageMetric
}

type updatePatchRecord struct {
	ReleaseDate string `json:"release_date"`
	Title       string `json:"title"`
	EventType   string `json:"event_type"`
	Summary     string `json:"summary"`
	SourceURL   string `json:"source_url"`
}

type updatePatchLink struct {
	Title     string
	SourceURL string
}

type updatePeriod struct {
	StartDate  string
	Label      string
	RangeLabel string
	PatchTitle string
	Summary    string
	Patches    []updatePatchLink
}

type updateReviewRate struct {
	Ready         bool
	TotalRaw      int64
	PositiveRaw   int64
	NegativeRaw   int64
	Total         string
	Positive      string
	Negative      string
	PositiveRate  string
	NegativeRate  string
	PositiveWidth int
	NegativeWidth int
}

type updateTagMovement struct {
	Name                    string
	PreviousCount           string
	CurrentCount            string
	PreviousPositivePercent string
	PreviousNegativePercent string
	CurrentPositivePercent  string
	CurrentNegativePercent  string
	NetChange               string
	ChangeClass             string
	LowSample               bool
}

type updateTagReviewRecord struct {
	RecommendationID string  `json:"recommendation_id"`
	TagKey           string  `json:"tag_key"`
	AspectSentiment  *string `json:"aspect_sentiment"`
	SteamReview      struct {
		CreatedAt *time.Time `json:"created_at"`
		Language  string     `json:"language"`
	} `json:"steam_reviews"`
}

type updateTagCounts struct {
	Total       int64
	Positive    int64
	Negative    int64
	Mixed       int64
	Neutral     int64
	Unclear     int64
	Unspecified int64
}

type lowInformationReviewSet struct {
	IDs           map[string]struct{}
	PositiveCount int64
	NegativeCount int64
}

type sentimentDefinition struct {
	Key      string
	Name     string
	CSSClass string
}

var tagCoverageSentimentDefinitions = []sentimentDefinition{
	{Key: "positive", Name: "Positive", CSSClass: "positive"},
	{Key: "mixed", Name: "Mixed", CSSClass: "mixed"},
	{Key: "negative", Name: "Negative", CSSClass: "negative"},
	{Key: "neutral", Name: "Neutral", CSSClass: "neutral"},
	{Key: "unclear", Name: "Unclear", CSSClass: "unclear"},
}

type dashboardPage struct {
	ProjectName             string
	OwnerName               string
	ReviewCount             string
	ReviewCountReady        bool
	ReviewCaption           string
	EnglishSelected         bool
	AllSelected             bool
	BreakdownReady          bool
	BreakdownError          string
	PositiveCount           string
	NegativeCount           string
	PositiveRaw             int64
	NegativeRaw             int64
	RatedTotal              int64
	PositivePercent         int
	NegativePercent         int
	ErrorMessage            string
	Language                string
	NegativePositiveReviews []negativePositiveReview
	NegativePositiveTotal   string
	NegativePositiveStart   int64
	NegativePositiveEnd     int64
	NegativePositivePage    int
	NegativePositivePages   int
	NegativePositiveHasPrev bool
	NegativePositiveHasNext bool
	NegativePositivePrevURL string
	NegativePositiveNextURL string
	NegativePositiveError   string
	IssueCombinationPairs   []issueCombinationPair
	IssueCombinationTags    []string
	IssueCombinationRows    []issueCombinationRow
	IssueCombinationError   string
	IssueCombinationTotal   string
	AnalysisTab             string
	InformativeOnly         bool
	TagOptions              []tagOption
	TagCountsReady          bool
	SelectedTagKey          string
	SelectedTagName         string
	SelectedTagDescription  string
	TagSentiments           []tagSentiment
	TagReviewCount          string
	TagReviewCountRaw       int64
	TagReviewTotal          string
	TagReviewTotalRaw       int64
	TagReviewShare          string
	TagReviewShareError     string
	TagBreakdownReady       bool
	TagBreakdownError       string
	TagCoverage             tagCoverage
	TagCoverageReady        bool
	TagCoverageError        string
	PersonalAnalysis        string
	UpdatePeriods           []updatePeriod
	SelectedUpdatePeriod    string
	UpdatePeriodLabel       string
	UpdatePeriodRange       string
	UpdatePeriodSummary     string
	SelectedUpdatePatches   []updatePatchLink
	UpdateAnalysis          string
	UpdatePreviousLabel     string
	UpdateCurrentRates      updateReviewRate
	UpdatePreviousRates     updateReviewRate
	UpdatePositiveChange    string
	UpdateNegativeChange    string
	UpdateHasPrevious       bool
	UpdateTagMovements      []updateTagMovement
	UpdatePeriodError       string
}

func main() {
	if err := loadDotEnv(".env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("Skipping .env: %v", err)
	}

	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}

	client := &http.Client{Timeout: 12 * time.Second}
	mux := http.NewServeMux()
	staticFiles, err := fs.Sub(dashboardFiles, "static")
	if err != nil {
		log.Fatal(err)
	}
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		language, err := normalizeLanguage(r.URL.Query().Get("language"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		page := dashboardPage{
			ProjectName:      "Steam Review Data Pipeline",
			OwnerName:        "Dylan",
			EnglishSelected:  language == "english",
			AllSelected:      language == "all",
			PersonalAnalysis: "No recorded analysis. Navigate to a different combination.",
		}
		if language == "english" {
			page.ReviewCaption = "English-language reviews stored"
		} else {
			page.ReviewCaption = "Reviews stored across all languages"
		}
		page.Language = language
		tab := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("tab")))
		if tab == "" {
			tab = "positive_negative"
		}
		if tab == "fun" {
			tab = "sentiment"
		}
		if tab != "sentiment" && tab != "informative" && tab != "updates" && tab != "negative_positive" && tab != "positive_negative" && tab != "issue_combinations" {
			http.Error(w, "unknown analysis tab", http.StatusBadRequest)
			return
		}
		page.AnalysisTab = tab
		page.InformativeOnly = tab == "informative"
		pageNum, err := parsePageNumber(r.URL.Query().Get("page"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		count, err := fetchReviewCount(r.Context(), client, cfg, language, nil)
		if err != nil {
			log.Printf("Supabase review count request failed: %v", err)
			page.ErrorMessage = "Could not load the review count from Supabase."
		} else {
			page.ReviewCount = formatCount(count)
			page.ReviewCountReady = true
		}
		positive := true
		negative := false
		positiveCount, positiveErr := fetchReviewCount(r.Context(), client, cfg, language, &positive)
		negativeCount, negativeErr := fetchReviewCount(r.Context(), client, cfg, language, &negative)
		if positiveErr != nil || negativeErr != nil {
			log.Printf("Supabase recommendation breakdown request failed: positive=%v negative=%v", positiveErr, negativeErr)
			page.BreakdownError = "Could not load recommendation counts."
		} else {
			page.PositiveRaw = positiveCount
			page.NegativeRaw = negativeCount
			page.PositiveCount = formatCount(positiveCount)
			page.NegativeCount = formatCount(negativeCount)
			page.RatedTotal = positiveCount + negativeCount
			if page.RatedTotal > 0 {
				page.PositivePercent = int(math.Round(float64(positiveCount) * 100 / float64(page.RatedTotal)))
				page.NegativePercent = 100 - page.PositivePercent
			} else {
				page.RatedTotal = 1 // A progress element requires a positive max value.
			}
			page.BreakdownReady = true
		}
		if tab == "updates" {
			if err := loadUpdatePeriodAnalysis(r.Context(), client, cfg, &page, r.URL.Query().Get("period")); err != nil {
				log.Printf("Supabase update-period analysis request failed: %v", err)
				page.UpdatePeriodError = "Could not load update-period analysis."
			}
		} else if tab == "sentiment" || tab == "informative" {
			excludedReviews := lowInformationReviewSet{IDs: make(map[string]struct{})}
			if page.InformativeOnly {
				excludedReviews, err = fetchLowInformationReviews(r.Context(), client, cfg)
				if err != nil {
					log.Printf("Supabase low-information exclusion request failed: %v", err)
					page.TagBreakdownError = "Could not load the low-information exclusions."
				}
			}
			if page.TagBreakdownError == "" {
				options, optionsErr := fetchActiveTagOptions(r.Context(), client, cfg)
				if optionsErr != nil {
					log.Printf("Supabase active tag catalog request failed: %v", optionsErr)
					page.TagBreakdownError = "Could not load the active tag list."
				} else {
					if page.InformativeOnly {
						informativeOptions := options[:0]
						for _, option := range options {
							if option.Key != "low_information" {
								informativeOptions = append(informativeOptions, option)
							}
						}
						options = informativeOptions
					}
					if len(options) == 0 {
						page.TagBreakdownError = "There are no active tags to analyze."
					}
				}
				if page.TagBreakdownError == "" {
					tagCounts, countErr := fetchTagReviewCounts(r.Context(), client, cfg, excludedReviews.IDs)
					if countErr != nil {
						log.Printf("Supabase tag review counts request failed; using catalog order: %v", countErr)
					} else {
						sortTagOptionsByReviewCount(options, tagCounts)
						page.TagCountsReady = true
					}
					page.TagOptions = options
					selectedKey := strings.TrimSpace(r.URL.Query().Get("tag"))
					if selectedKey == "" {
						selectedKey = "fun"
					}
					for _, option := range options {
						if option.Key == selectedKey {
							page.SelectedTagKey = option.Key
							page.SelectedTagName = option.Name
							page.SelectedTagDescription = option.Description
							break
						}
					}
					if page.SelectedTagKey == "" {
						if page.InformativeOnly && selectedKey == "low_information" {
							page.TagBreakdownError = "Low Information is excluded from this view. Choose another tag."
						} else {
							page.TagBreakdownError = "That tag is not active. Choose another tag."
						}
					} else {
						breakdown, total, breakdownErr := fetchTagSentiments(r.Context(), client, cfg, page.SelectedTagKey, excludedReviews.IDs)
						if breakdownErr != nil {
							log.Printf("Supabase tag sentiment request failed: tag=%s error=%v", page.SelectedTagKey, breakdownErr)
							page.TagBreakdownError = "Could not load sentiment for this tag."
						} else {
							page.TagSentiments = breakdown
							page.TagReviewCountRaw = total
							page.TagReviewCount = formatCount(total)
							page.TagBreakdownReady = true
							totalEnglishReviews, totalEnglishErr := fetchReviewCount(r.Context(), client, cfg, "english", nil)
							if totalEnglishErr != nil {
								log.Printf("Supabase English review total request failed for tag coverage: tag=%s error=%v", page.SelectedTagKey, totalEnglishErr)
								page.TagReviewShareError = "Could not calculate the share of English reviews."
							} else {
								if page.InformativeOnly {
									totalEnglishReviews -= int64(len(excludedReviews.IDs))
									if totalEnglishReviews < 0 {
										totalEnglishReviews = 0
									}
								}
								page.TagReviewTotalRaw = totalEnglishReviews
								page.TagReviewTotal = formatCount(totalEnglishReviews)
								if totalEnglishReviews > 0 {
									page.TagReviewShare = fmt.Sprintf("%.1f", float64(total)*100/float64(totalEnglishReviews))
								} else {
									page.TagReviewShare = "0.0"
								}
							}
						}
						analysis, analysisErr := fetchDylanAnalysis(r.Context(), client, cfg, tab, page.SelectedTagKey)
						if analysisErr != nil {
							log.Printf("Supabase personal analysis request failed: tab=%s tag=%s error=%v", tab, page.SelectedTagKey, analysisErr)
							page.PersonalAnalysis = "Could not load analysis from Supabase."
						} else if analysis != "" {
							page.PersonalAnalysis = analysis
						}
						coverage, coverageErr := fetchTagCoverage(r.Context(), client, cfg, page.SelectedTagKey, excludedReviews)
						if coverageErr != nil {
							log.Printf("Supabase tag coverage request failed: tag=%s error=%v", page.SelectedTagKey, coverageErr)
							page.TagCoverageError = "Could not load coverage for this tag."
						} else {
							page.TagCoverage = coverage
							page.TagCoverageReady = true
						}
					}
				}
			}
		} else if tab == "negative_positive" || tab == "positive_negative" {
			reviews, total, reviewsErr := fetchTaggedReviews(r.Context(), client, cfg, language, pageNum, tab)
			if reviewsErr != nil {
				log.Printf("Supabase tagged review list request failed: tab=%s error=%v", tab, reviewsErr)
				page.NegativePositiveError = "Could not load reviews for this view."
			} else {
				page.NegativePositivePages = int((total + negativePositivePageSize - 1) / negativePositivePageSize)
				if page.NegativePositivePages < 1 {
					page.NegativePositivePages = 1
				}
				if pageNum > page.NegativePositivePages {
					pageNum = page.NegativePositivePages
					reviews, total, reviewsErr = fetchTaggedReviews(r.Context(), client, cfg, language, pageNum, tab)
				}
				if reviewsErr != nil {
					log.Printf("Supabase tagged review list page request failed: tab=%s error=%v", tab, reviewsErr)
					page.NegativePositiveError = "Could not load this page of reviews."
				} else {
					for i := range reviews {
						reviews[i].CreatedAtLabel = formatReviewDate(reviews[i].CreatedAt)
						reviews[i].PlaytimeLabel = formatPlaytime(reviews[i].PlaytimeAtReviewMinutes)
						if tab == "positive_negative" {
							reviews[i].PositiveTagCountLabel = formatCount(int64(reviews[i].NegativeTagCount))
						} else {
							reviews[i].PositiveTagCountLabel = formatCount(int64(reviews[i].PositiveTagCount))
						}
						for j := range reviews[i].Tags {
							reviews[i].Tags[j].SentimentName, reviews[i].Tags[j].CSSClass = formatTagSentiment(reviews[i].Tags[j].Sentiment)
						}
					}
					page.NegativePositiveReviews = reviews
					page.NegativePositiveTotal = formatCount(total)
					page.NegativePositivePage = pageNum
					page.NegativePositiveHasPrev = pageNum > 1
					page.NegativePositiveHasNext = pageNum < page.NegativePositivePages
					if total > 0 {
						page.NegativePositiveStart = int64((pageNum-1)*negativePositivePageSize) + 1
						page.NegativePositiveEnd = page.NegativePositiveStart + int64(len(reviews)) - 1
					}
					page.NegativePositivePrevURL = taggedReviewPageURL(tab, language, pageNum-1)
					page.NegativePositiveNextURL = taggedReviewPageURL(tab, language, pageNum+1)
				}
			}
		} else if tab == "issue_combinations" {
			pairs, pairsErr := fetchIssueCombinations(r.Context(), client, cfg, language)
			if pairsErr != nil {
				log.Printf("Supabase issue combination request failed: %v", pairsErr)
				page.IssueCombinationError = "Could not load issue combinations."
			} else {
				page.IssueCombinationPairs, page.IssueCombinationTags, page.IssueCombinationRows = buildIssueCombinationMatrix(pairs)
				page.IssueCombinationTotal = formatCount(int64(len(pairs)))
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := dashboardTemplate.Execute(w, page); err != nil {
			log.Printf("Render dashboard: %v", err)
		}
	})
	mux.HandleFunc("GET /api/summary", func(w http.ResponseWriter, r *http.Request) {
		language, err := normalizeLanguage(r.URL.Query().Get("language"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		count, err := fetchReviewCount(r.Context(), client, cfg, language, nil)
		if err != nil {
			log.Printf("Supabase review count request failed: %v", err)
			http.Error(w, "Could not load review count from Supabase", http.StatusBadGateway)
			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(summary{
			AppID:       appID,
			Language:    language,
			ReviewCount: count,
			FetchedAt:   time.Now().UTC(),
		})
	})
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFiles))))

	port := strings.TrimSpace(os.Getenv("PORT"))
	listenHost := "127.0.0.1"
	if port == "" {
		port = "8080"
	} else {
		// Cloud Run probes the container over its network interface, not loopback.
		listenHost = "0.0.0.0"
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		log.Fatalf("invalid PORT %q: expected a port between 1 and 65535", port)
	}

	server := &http.Server{
		Addr:              fmt.Sprintf("%s:%d", listenHost, portNumber),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Dashboard running at http://%s", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func formatCount(count int64) string {
	value := strconv.FormatInt(count, 10)
	for i := len(value) - 3; i > 0; i -= 3 {
		value = value[:i] + "," + value[i:]
	}
	return value
}

func loadConfig() (config, error) {
	var cfg config
	if err := readJSON("config.public.json", &cfg); err != nil && !errors.Is(err, os.ErrNotExist) {
		return cfg, fmt.Errorf("read config.public.json: %w", err)
	}
	var secret struct {
		SupabaseSecretKey  string `json:"SUPABASE_SECRET_KEY"`
		SupabaseServiceKey string `json:"SUPABASE_SERVICE_KEY"`
	}
	if err := readJSON("config.secret.json", &secret); err != nil && !errors.Is(err, os.ErrNotExist) {
		return cfg, fmt.Errorf("read config.secret.json: %w", err)
	}
	if cfg.SupabaseAPIKey == "" {
		cfg.SupabaseAPIKey = secret.SupabaseSecretKey
	}
	if cfg.SupabaseAPIKey == "" {
		cfg.SupabaseAPIKey = secret.SupabaseServiceKey
	}
	if value := os.Getenv("SUPABASE_URL"); value != "" {
		cfg.SupabaseURL = value
	}
	if value := os.Getenv("SUPABASE_SECRET_KEY"); value != "" {
		cfg.SupabaseAPIKey = value
	} else if value := os.Getenv("SUPABASE_SERVICE_KEY"); value != "" {
		cfg.SupabaseAPIKey = value
	}
	if cfg.SupabaseURL == "" || cfg.SupabaseAPIKey == "" {
		return cfg, errors.New("configure SUPABASE_URL and SUPABASE_SECRET_KEY in .env, or use config.public.json and config.secret.json")
	}
	parsed, err := url.Parse(cfg.SupabaseURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return cfg, errors.New("SUPABASE_URL must be a valid https URL")
	}
	cfg.SupabaseURL = strings.TrimRight(cfg.SupabaseURL, "/")
	return cfg, nil
}

func setSupabaseAPIKey(req *http.Request, apiKey string) {
	req.Header.Set("apikey", apiKey)
	// New Supabase secret keys are opaque API keys, not JWTs. Sending one as a
	// Bearer token makes Supabase reject the request as an invalid JWT.
	if !strings.HasPrefix(apiKey, "sb_secret_") && !strings.HasPrefix(apiKey, "sb_publishable_") {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
}

func readJSON(path string, target any) error {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func loadDotEnv(path string) error {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), "\"'")
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, value)
		}
	}
	return nil
}

func normalizeLanguage(language string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "", "english":
		return "english", nil
	case "all":
		return "all", nil
	default:
		return "", errors.New("language must be 'english' or 'all'")
	}
}

func parsePageNumber(value string) (int, error) {
	if value == "" {
		return 1, nil
	}
	page, err := strconv.Atoi(value)
	if err != nil || page < 1 || page > 100000 {
		return 0, errors.New("page must be a positive integer")
	}
	return page, nil
}

func taggedReviewPageURL(tab, language string, page int) string {
	return fmt.Sprintf("/?tab=%s&language=%s&page=%d", tab, language, page)
}

func formatReviewDate(createdAt *time.Time) string {
	if createdAt == nil {
		return "Date unavailable"
	}
	return createdAt.Format("Jan 2, 2006")
}

func formatPlaytime(minutes *int) string {
	if minutes == nil {
		return "Playtime unavailable"
	}
	return fmt.Sprintf("%d min played", *minutes)
}

func formatTagSentiment(sentiment *string) (string, string) {
	if sentiment == nil {
		return "Unspecified", "unspecified"
	}
	switch *sentiment {
	case "positive":
		return "Positive", "positive"
	case "mixed":
		return "Mixed", "mixed"
	case "negative":
		return "Negative", "negative"
	case "neutral":
		return "Neutral", "neutral"
	case "unclear":
		return "Unclear", "unclear"
	default:
		return "Unspecified", "unspecified"
	}
}

func fetchTaggedReviews(requestContext context.Context, client *http.Client, cfg config, language string, page int, tab string) ([]negativePositiveReview, int64, error) {
	viewName := "negative_reviews_positive_tags"
	countColumn := "positive_tag_count"
	if tab == "positive_negative" {
		viewName = "positive_reviews_negative_tags"
		countColumn = "negative_tag_count"
	}
	endpoint, err := url.Parse(cfg.SupabaseURL + "/rest/v1/" + viewName)
	if err != nil {
		return nil, 0, err
	}
	query := endpoint.Query()
	query.Set("select", "recommendation_id,review_text,created_at,playtime_at_review_minutes,language,"+countColumn+",tags")
	query.Set("app_id", "eq."+strconv.Itoa(appID))
	query.Set("order", countColumn+".desc,created_at.desc.nullslast,recommendation_id.asc")
	if language == "english" {
		query.Set("language", "eq.english")
	}
	endpoint.RawQuery = query.Encode()

	start := (page - 1) * negativePositivePageSize
	end := start + negativePositivePageSize - 1
	req, err := http.NewRequestWithContext(requestContext, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, 0, err
	}
	setSupabaseAPIKey(req, cfg.SupabaseAPIKey)
	req.Header.Set("Prefer", "count=exact")
	req.Header.Set("Range", fmt.Sprintf("%d-%d", start, end))

	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return nil, 0, fmt.Errorf("Supabase returned HTTP %d", resp.StatusCode)
	}

	contentRange := resp.Header.Get("Content-Range")
	_, totalValue, ok := strings.Cut(contentRange, "/")
	if !ok || totalValue == "*" {
		return nil, 0, errors.New("Supabase response did not include an exact tagged review count")
	}
	total, err := strconv.ParseInt(totalValue, 10, 64)
	if err != nil {
		return nil, 0, fmt.Errorf("parse Supabase negative-positive review count %q: %w", totalValue, err)
	}

	var reviews []negativePositiveReview
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 5<<20))
	if err := decoder.Decode(&reviews); err != nil {
		return nil, 0, fmt.Errorf("decode negative-positive reviews: %w", err)
	}
	return reviews, total, nil
}

func fetchIssueCombinations(requestContext context.Context, client *http.Client, cfg config, language string) ([]issueCombinationPair, error) {
	endpoint, err := url.Parse(cfg.SupabaseURL + "/rest/v1/negative_tag_combinations")
	if err != nil {
		return nil, err
	}
	query := endpoint.Query()
	query.Set("select", "tag_a_key,tag_a_name,tag_b_key,tag_b_name,review_count")
	query.Set("app_id", "eq."+strconv.Itoa(appID))
	query.Set("order", "review_count.desc,tag_a_name.asc,tag_b_name.asc")
	query.Set("limit", "5000")
	if language == "english" {
		query.Set("language", "eq.english")
	}
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(requestContext, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	setSupabaseAPIKey(req, cfg.SupabaseAPIKey)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("Supabase returned HTTP %d", resp.StatusCode)
	}

	var pairs []issueCombinationPair
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 5<<20))
	if err := decoder.Decode(&pairs); err != nil {
		return nil, fmt.Errorf("decode issue combinations: %w", err)
	}
	// `boring` remains the stable database key for existing assignments, but
	// its user-facing catalog label is now Engagement. Normalize the display
	// name here as well so this page stays correct if PostgREST serves an older
	// cached view definition or row label.
	for i := range pairs {
		if pairs[i].TagAKey == "boring" {
			pairs[i].TagAName = "Engagement"
		}
		if pairs[i].TagBKey == "boring" {
			pairs[i].TagBName = "Engagement"
		}
	}

	// The view groups by language so the global language switch can filter it.
	// Combine those rows again for the all-languages view.
	combined := make(map[string]issueCombinationPair, len(pairs))
	for _, pair := range pairs {
		key := pair.TagAKey + "\x00" + pair.TagBKey
		current, exists := combined[key]
		if !exists {
			current = pair
			current.ReviewCount = 0
		}
		current.ReviewCount += pair.ReviewCount
		combined[key] = current
	}
	pairs = make([]issueCombinationPair, 0, len(combined))
	for _, pair := range combined {
		pairs = append(pairs, pair)
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].ReviewCount == pairs[j].ReviewCount {
			if pairs[i].TagAName == pairs[j].TagAName {
				return pairs[i].TagBName < pairs[j].TagBName
			}
			return pairs[i].TagAName < pairs[j].TagAName
		}
		return pairs[i].ReviewCount > pairs[j].ReviewCount
	})
	return pairs, nil
}

func buildIssueCombinationMatrix(pairs []issueCombinationPair) ([]issueCombinationPair, []string, []issueCombinationRow) {
	if len(pairs) == 0 {
		return nil, nil, nil
	}

	tagNames := make(map[string]string)
	tagFrequency := make(map[string]int64)
	pairCounts := make(map[string]int64, len(pairs))
	var maxCount int64
	for i := range pairs {
		pair := &pairs[i]
		pair.CountLabel = formatCount(pair.ReviewCount)
		tagNames[pair.TagAKey] = pair.TagAName
		tagNames[pair.TagBKey] = pair.TagBName
		tagFrequency[pair.TagAKey] += pair.ReviewCount
		tagFrequency[pair.TagBKey] += pair.ReviewCount
		pairCounts[pair.TagAKey+"\x00"+pair.TagBKey] = pair.ReviewCount
		if pair.ReviewCount > maxCount {
			maxCount = pair.ReviewCount
		}
	}

	for i := range pairs {
		pairs[i].BarWidth = int(math.Round(float64(pairs[i].ReviewCount) * 100 / float64(maxCount)))
		if pairs[i].BarWidth < 2 {
			pairs[i].BarWidth = 2
		}
	}

	tags := make([]string, 0, len(tagNames))
	for key := range tagNames {
		tags = append(tags, key)
	}
	sort.Slice(tags, func(i, j int) bool {
		if tagFrequency[tags[i]] == tagFrequency[tags[j]] {
			return tagNames[tags[i]] < tagNames[tags[j]]
		}
		return tagFrequency[tags[i]] > tagFrequency[tags[j]]
	})

	rows := make([]issueCombinationRow, 0, len(tags))
	for _, rowKey := range tags {
		row := issueCombinationRow{TagName: tagNames[rowKey], Cells: make([]issueCombinationCell, 0, len(tags))}
		for _, columnKey := range tags {
			if rowKey == columnKey {
				row.Cells = append(row.Cells, issueCombinationCell{CountLabel: "—", HeatClass: "heat-diagonal", Title: tagNames[rowKey] + " (same tag)"})
				continue
			}
			a, b := rowKey, columnKey
			if a > b {
				a, b = b, a
			}
			count := pairCounts[a+"\x00"+b]
			cell := issueCombinationCell{Count: count, Title: fmt.Sprintf("%s and %s: %s reviews", tagNames[rowKey], tagNames[columnKey], formatCount(count))}
			if count == 0 {
				cell.HeatClass = "heat-empty"
				cell.CountLabel = "·"
			} else {
				ratio := float64(count) / float64(maxCount)
				switch {
				case ratio >= .8:
					cell.HeatClass = "heat-5"
				case ratio >= .6:
					cell.HeatClass = "heat-4"
				case ratio >= .4:
					cell.HeatClass = "heat-3"
				case ratio >= .2:
					cell.HeatClass = "heat-2"
				default:
					cell.HeatClass = "heat-1"
				}
				cell.CountLabel = formatCount(count)
			}
			row.Cells = append(row.Cells, cell)
		}
		rows = append(rows, row)
	}

	if len(pairs) > 10 {
		pairs = pairs[:10]
	}
	displayTags := make([]string, 0, len(tags))
	for _, key := range tags {
		displayTags = append(displayTags, tagNames[key])
	}
	return pairs, displayTags, rows
}

type tagSentimentRecord struct {
	RecommendationID string  `json:"recommendation_id"`
	AspectSentiment  *string `json:"aspect_sentiment"`
}

func fetchActiveTagOptions(requestContext context.Context, client *http.Client, cfg config) ([]tagOption, error) {
	endpoint, err := url.Parse(cfg.SupabaseURL + "/rest/v1/review_tags")
	if err != nil {
		return nil, err
	}
	query := endpoint.Query()
	query.Set("select", "tag_key,name,category,description")
	query.Set("is_active", "eq.true")
	query.Set("order", "category.asc,name.asc")
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(requestContext, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	setSupabaseAPIKey(req, cfg.SupabaseAPIKey)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("Supabase returned HTTP %d for active tag catalog", resp.StatusCode)
	}
	var options []tagOption
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&options); err != nil {
		return nil, fmt.Errorf("decode active tag catalog: %w", err)
	}
	return options, nil
}

type tagAssignmentCountRecord struct {
	TagKey           string `json:"tag_key"`
	RecommendationID string `json:"recommendation_id"`
}

func fetchTagReviewCounts(requestContext context.Context, client *http.Client, cfg config, excludedIDs map[string]struct{}) (map[string]int64, error) {
	endpoint, err := url.Parse(cfg.SupabaseURL + "/rest/v1/steam_review_tag_assignments")
	if err != nil {
		return nil, err
	}
	query := endpoint.Query()
	query.Set("select", "tag_key,recommendation_id,steam_reviews!inner(language)")
	query.Set("app_id", "eq."+strconv.Itoa(appID))
	query.Set("steam_reviews.language", "eq.english")
	query.Set("order", "tag_key.asc,recommendation_id.asc")
	endpoint.RawQuery = query.Encode()

	counts := make(map[string]int64)
	const pageSize = 1000
	var start int64
	for {
		req, err := http.NewRequestWithContext(requestContext, http.MethodGet, endpoint.String(), nil)
		if err != nil {
			return nil, err
		}
		setSupabaseAPIKey(req, cfg.SupabaseAPIKey)
		req.Header.Set("Range-Unit", "items")
		req.Header.Set("Range", fmt.Sprintf("%d-%d", start, start+pageSize-1))

		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
			resp.Body.Close()
			return nil, fmt.Errorf("Supabase returned HTTP %d for tag review counts", resp.StatusCode)
		}
		var records []tagAssignmentCountRecord
		decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&records)
		resp.Body.Close()
		if decodeErr != nil {
			return nil, fmt.Errorf("decode tag review counts: %w", decodeErr)
		}
		for _, record := range records {
			if _, excluded := excludedIDs[record.RecommendationID]; excluded {
				continue
			}
			counts[record.TagKey]++
		}
		if len(records) < pageSize {
			break
		}
		start += int64(len(records))
	}
	return counts, nil
}

func sortTagOptionsByReviewCount(options []tagOption, counts map[string]int64) {
	for i := range options {
		options[i].ReviewCount = counts[options[i].Key]
	}
	sort.SliceStable(options, func(i, j int) bool {
		if options[i].ReviewCount == options[j].ReviewCount {
			return strings.ToLower(options[i].Name) < strings.ToLower(options[j].Name)
		}
		return options[i].ReviewCount > options[j].ReviewCount
	})
}

func loadUpdatePeriodAnalysis(requestContext context.Context, client *http.Client, cfg config, page *dashboardPage, requestedPeriod string) error {
	periods, err := fetchUpdatePeriods(requestContext, client, cfg)
	if err != nil {
		return err
	}
	if len(periods) == 0 {
		return errors.New("no update periods are configured")
	}

	selectedIndex := len(periods) - 1
	for i := range periods {
		if periods[i].StartDate == requestedPeriod {
			selectedIndex = i
			break
		}
	}
	page.UpdatePeriods = periods
	selected := periods[selectedIndex]
	page.SelectedUpdatePeriod = selected.StartDate
	page.UpdatePeriodLabel = selected.Label
	page.UpdatePeriodRange = selected.RangeLabel
	page.UpdatePeriodSummary = selected.Summary
	page.SelectedUpdatePatches = selected.Patches
	page.UpdateAnalysis = "No recorded analysis. Navigate to a different combination."
	analysis, analysisErr := fetchUpdatePeriodAnalysis(requestContext, client, cfg, selected.StartDate)
	if analysisErr != nil {
		log.Printf("Supabase update-period personal analysis request failed: date=%s error=%v", selected.StartDate, analysisErr)
		page.UpdateAnalysis = "Could not load analysis from Supabase."
	} else if analysis != "" {
		page.UpdateAnalysis = analysis
	}

	currentEnd := ""
	if selectedIndex+1 < len(periods) {
		currentEnd = periods[selectedIndex+1].StartDate
	}
	page.UpdateCurrentRates, err = fetchReviewPeriodRate(requestContext, client, cfg, selected.StartDate, currentEnd)
	if err != nil {
		return fmt.Errorf("load selected-period recommendation rates: %w", err)
	}
	if selectedIndex == 0 {
		return nil
	}

	previous := periods[selectedIndex-1]
	page.UpdateHasPrevious = true
	page.UpdatePreviousLabel = previous.RangeLabel
	page.UpdatePreviousRates, err = fetchReviewPeriodRate(requestContext, client, cfg, previous.StartDate, selected.StartDate)
	if err != nil {
		return fmt.Errorf("load previous-period recommendation rates: %w", err)
	}
	if page.UpdateCurrentRates.Ready && page.UpdatePreviousRates.Ready {
		positiveDelta := parsePercent(page.UpdateCurrentRates.PositiveRate) - parsePercent(page.UpdatePreviousRates.PositiveRate)
		negativeDelta := parsePercent(page.UpdateCurrentRates.NegativeRate) - parsePercent(page.UpdatePreviousRates.NegativeRate)
		page.UpdatePositiveChange = formatSignedPercentagePoints(positiveDelta)
		page.UpdateNegativeChange = formatSignedPercentagePoints(negativeDelta)
	}

	tagOptions, err := fetchActiveTagOptions(requestContext, client, cfg)
	if err != nil {
		return fmt.Errorf("load active tags for update comparison: %w", err)
	}
	excluded, err := fetchLowInformationReviews(requestContext, client, cfg)
	if err != nil {
		return fmt.Errorf("load low-information review exclusions: %w", err)
	}
	tagRecords, err := fetchUpdateTagRecords(requestContext, client, cfg, tagOptions, previous.StartDate, currentEnd)
	if err != nil {
		return fmt.Errorf("load tag sentiment across update periods: %w", err)
	}
	page.UpdateTagMovements = buildUpdateTagMovements(tagOptions, tagRecords, excluded.IDs, previous.StartDate, selected.StartDate, currentEnd)
	return nil
}

func fetchUpdatePeriods(requestContext context.Context, client *http.Client, cfg config) ([]updatePeriod, error) {
	endpoint, err := url.Parse(cfg.SupabaseURL + "/rest/v1/game_update_patches")
	if err != nil {
		return nil, err
	}
	query := endpoint.Query()
	query.Set("select", "release_date,title,event_type,summary,source_url")
	query.Set("app_id", "eq."+strconv.Itoa(appID))
	query.Set("order", "release_date.asc,title.asc")
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(requestContext, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	setSupabaseAPIKey(req, cfg.SupabaseAPIKey)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("Supabase returned HTTP %d for game update patches", resp.StatusCode)
	}
	var patches []updatePatchRecord
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&patches); err != nil {
		return nil, fmt.Errorf("decode game update patches: %w", err)
	}

	periods := make([]updatePeriod, 0, len(patches))
	for _, patch := range patches {
		if len(periods) == 0 || periods[len(periods)-1].StartDate != patch.ReleaseDate {
			date, parseErr := time.Parse("2006-01-02", patch.ReleaseDate)
			if parseErr != nil {
				return nil, fmt.Errorf("parse patch release date %q: %w", patch.ReleaseDate, parseErr)
			}
			periods = append(periods, updatePeriod{
				StartDate: patch.ReleaseDate,
				Label:     date.Format("Jan 2, 2006"),
			})
		}
		period := &periods[len(periods)-1]
		period.Patches = append(period.Patches, updatePatchLink{Title: patch.Title, SourceURL: patch.SourceURL})
		if period.PatchTitle == "" {
			period.PatchTitle = patch.Title
		} else {
			period.PatchTitle += " · " + patch.Title
		}
		if strings.TrimSpace(patch.Summary) != "" {
			if period.Summary != "" {
				period.Summary += " "
			}
			period.Summary += strings.TrimSpace(patch.Summary)
		}
	}

	for i := range periods {
		start, _ := time.Parse("2006-01-02", periods[i].StartDate)
		titles := strings.Split(periods[i].PatchTitle, " · ")
		periods[i].Label = start.Format("Jan 2, 2006") + " · " + titles[0]
		if len(titles) > 1 {
			additionalBuilds := len(titles) - 1
			buildLabel := "build"
			if additionalBuilds > 1 {
				buildLabel = "builds"
			}
			periods[i].Label += fmt.Sprintf(" (+%d more %s)", additionalBuilds, buildLabel)
		}
		if i+1 < len(periods) {
			next, _ := time.Parse("2006-01-02", periods[i+1].StartDate)
			lastDay := next.AddDate(0, 0, -1)
			periods[i].RangeLabel = start.Format("Jan 2") + "–" + lastDay.Format("Jan 2, 2006") + " (UTC dates)"
		} else {
			periods[i].RangeLabel = start.Format("Jan 2, 2006") + "–present (UTC dates)"
		}
	}
	return periods, nil
}

func fetchReviewPeriodRate(requestContext context.Context, client *http.Client, cfg config, startDate, endDate string) (updateReviewRate, error) {
	positive := true
	negative := false
	positiveCount, err := fetchReviewCountInDateRange(requestContext, client, cfg, startDate, endDate, &positive)
	if err != nil {
		return updateReviewRate{}, err
	}
	negativeCount, err := fetchReviewCountInDateRange(requestContext, client, cfg, startDate, endDate, &negative)
	if err != nil {
		return updateReviewRate{}, err
	}
	total := positiveCount + negativeCount
	rate := updateReviewRate{
		Ready:       total > 0,
		TotalRaw:    total,
		PositiveRaw: positiveCount,
		NegativeRaw: negativeCount,
		Total:       formatCount(total),
		Positive:    formatCount(positiveCount),
		Negative:    formatCount(negativeCount),
	}
	if total == 0 {
		rate.PositiveRate = "0.0"
		rate.NegativeRate = "0.0"
		return rate, nil
	}
	positivePercent := float64(positiveCount) * 100 / float64(total)
	negativePercent := float64(negativeCount) * 100 / float64(total)
	rate.PositiveRate = fmt.Sprintf("%.1f", positivePercent)
	rate.NegativeRate = fmt.Sprintf("%.1f", negativePercent)
	rate.PositiveWidth = int(math.Round(positivePercent))
	rate.NegativeWidth = int(math.Round(negativePercent))
	return rate, nil
}

func fetchReviewCountInDateRange(requestContext context.Context, client *http.Client, cfg config, startDate, endDate string, votedUp *bool) (int64, error) {
	endpoint, err := url.Parse(cfg.SupabaseURL + "/rest/v1/steam_reviews")
	if err != nil {
		return 0, err
	}
	query := endpoint.Query()
	query.Set("select", "recommendation_id")
	query.Set("app_id", "eq."+strconv.Itoa(appID))
	query.Set("language", "eq.english")
	query.Set("created_at", "gte."+startDate+"T00:00:00Z")
	if endDate != "" {
		query.Set("created_at", "lt."+endDate+"T00:00:00Z")
		query.Add("created_at", "gte."+startDate+"T00:00:00Z")
	}
	if votedUp != nil {
		query.Set("voted_up", "eq."+strconv.FormatBool(*votedUp))
	}
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(requestContext, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return 0, err
	}
	setSupabaseAPIKey(req, cfg.SupabaseAPIKey)
	req.Header.Set("Prefer", "count=exact")
	req.Header.Set("Range", "0-0")
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return 0, fmt.Errorf("Supabase returned HTTP %d for period review count", resp.StatusCode)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_, total, ok := strings.Cut(resp.Header.Get("Content-Range"), "/")
	if !ok || total == "*" {
		return 0, errors.New("Supabase response did not include an exact period count")
	}
	count, err := strconv.ParseInt(total, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse Supabase period count %q: %w", total, err)
	}
	return count, nil
}

func fetchUpdateTagRecords(requestContext context.Context, client *http.Client, cfg config, options []tagOption, startDate, endDate string) ([]updateTagReviewRecord, error) {
	endpoint, err := url.Parse(cfg.SupabaseURL + "/rest/v1/steam_review_tag_assignments")
	if err != nil {
		return nil, err
	}
	query := endpoint.Query()
	query.Set("select", "recommendation_id,tag_key,aspect_sentiment,steam_reviews!inner(created_at,language)")
	query.Set("app_id", "eq."+strconv.Itoa(appID))
	tagKeys := make([]string, 0, len(options))
	for _, option := range options {
		if option.Key != "low_information" {
			tagKeys = append(tagKeys, option.Key)
		}
	}
	if len(tagKeys) == 0 {
		return nil, nil
	}
	query.Set("tag_key", "in.("+strings.Join(tagKeys, ",")+")")
	query.Set("steam_reviews.language", "eq.english")
	query.Set("steam_reviews.created_at", "gte."+startDate+"T00:00:00Z")
	if endDate != "" {
		query.Add("steam_reviews.created_at", "lt."+endDate+"T00:00:00Z")
	}
	query.Set("order", "recommendation_id.asc,tag_key.asc")
	endpoint.RawQuery = query.Encode()

	const pageSize = 1000
	records := make([]updateTagReviewRecord, 0)
	var start int64
	for {
		req, err := http.NewRequestWithContext(requestContext, http.MethodGet, endpoint.String(), nil)
		if err != nil {
			return nil, err
		}
		setSupabaseAPIKey(req, cfg.SupabaseAPIKey)
		req.Header.Set("Range-Unit", "items")
		req.Header.Set("Range", fmt.Sprintf("%d-%d", start, start+pageSize-1))
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
			resp.Body.Close()
			return nil, fmt.Errorf("Supabase returned HTTP %d for update-period tag assignments", resp.StatusCode)
		}
		var batch []updateTagReviewRecord
		decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&batch)
		resp.Body.Close()
		if decodeErr != nil {
			return nil, fmt.Errorf("decode update-period tag assignments: %w", decodeErr)
		}
		records = append(records, batch...)
		if len(batch) < pageSize {
			break
		}
		start += int64(len(batch))
	}
	return records, nil
}

func buildUpdateTagMovements(options []tagOption, records []updateTagReviewRecord, excludedIDs map[string]struct{}, previousStart, currentStart, currentEnd string) []updateTagMovement {
	previousCounts := make(map[string]updateTagCounts)
	currentCounts := make(map[string]updateTagCounts)
	for _, record := range records {
		if _, excluded := excludedIDs[record.RecommendationID]; excluded {
			continue
		}
		if record.SteamReview.CreatedAt == nil {
			continue
		}
		date := record.SteamReview.CreatedAt.UTC().Format("2006-01-02")
		var counts updateTagCounts
		if date >= currentStart && (currentEnd == "" || date < currentEnd) {
			counts = currentCounts[record.TagKey]
			counts.Total++
			if record.AspectSentiment == nil {
				counts.Unspecified++
			} else {
				switch *record.AspectSentiment {
				case "positive":
					counts.Positive++
				case "negative":
					counts.Negative++
				case "mixed":
					counts.Mixed++
				case "neutral":
					counts.Neutral++
				case "unclear":
					counts.Unclear++
				}
			}
			currentCounts[record.TagKey] = counts
		} else if date >= previousStart && date < currentStart {
			counts = previousCounts[record.TagKey]
			counts.Total++
			if record.AspectSentiment == nil {
				counts.Unspecified++
			} else {
				switch *record.AspectSentiment {
				case "positive":
					counts.Positive++
				case "negative":
					counts.Negative++
				case "mixed":
					counts.Mixed++
				case "neutral":
					counts.Neutral++
				case "unclear":
					counts.Unclear++
				}
			}
			previousCounts[record.TagKey] = counts
		}
	}

	movements := make([]updateTagMovement, 0, len(options))
	for _, option := range options {
		if option.Key == "low_information" {
			continue
		}
		previous := previousCounts[option.Key]
		current := currentCounts[option.Key]
		previousPositive, previousNegative := sentimentShares(previous)
		currentPositive, currentNegative := sentimentShares(current)
		delta := (currentPositive - currentNegative) - (previousPositive - previousNegative)
		changeClass := "steady"
		if delta > 0.05 {
			changeClass = "improved"
		} else if delta < -0.05 {
			changeClass = "declined"
		}
		movements = append(movements, updateTagMovement{
			Name:                    option.Name,
			PreviousCount:           formatCount(previous.Total),
			CurrentCount:            formatCount(current.Total),
			PreviousPositivePercent: fmt.Sprintf("%.1f", previousPositive),
			PreviousNegativePercent: fmt.Sprintf("%.1f", previousNegative),
			CurrentPositivePercent:  fmt.Sprintf("%.1f", currentPositive),
			CurrentNegativePercent:  fmt.Sprintf("%.1f", currentNegative),
			NetChange:               formatSignedPercentagePoints(delta),
			ChangeClass:             changeClass,
			LowSample:               previous.Total < 10 || current.Total < 10,
		})
	}
	sort.SliceStable(movements, func(i, j int) bool {
		if movements[i].LowSample != movements[j].LowSample {
			return !movements[i].LowSample
		}
		deltaI := parsePercent(strings.TrimSuffix(movements[i].NetChange, " pp"))
		deltaJ := parsePercent(strings.TrimSuffix(movements[j].NetChange, " pp"))
		if deltaI == deltaJ {
			return strings.ToLower(movements[i].Name) < strings.ToLower(movements[j].Name)
		}
		return deltaI > deltaJ
	})
	return movements
}

func sentimentShares(counts updateTagCounts) (float64, float64) {
	if counts.Total == 0 {
		return 0, 0
	}
	return float64(counts.Positive) * 100 / float64(counts.Total), float64(counts.Negative) * 100 / float64(counts.Total)
}

func formatSignedPercentagePoints(value float64) string {
	return fmt.Sprintf("%+.1f pp", math.Round(value*10)/10)
}

func parsePercent(value string) float64 {
	parsed, _ := strconv.ParseFloat(value, 64)
	return parsed
}

type dylanAnalysisRecord struct {
	AnalysisText string `json:"analysis_text"`
}

func fetchDylanAnalysis(requestContext context.Context, client *http.Client, cfg config, dashboardPage, tagKey string) (string, error) {
	endpoint, err := url.Parse(cfg.SupabaseURL + "/rest/v1/dylan_analysis")
	if err != nil {
		return "", err
	}
	query := endpoint.Query()
	query.Set("select", "analysis_text")
	query.Set("app_id", "eq."+strconv.Itoa(appID))
	query.Set("dashboard_page", "eq."+dashboardPage)
	query.Set("tag_key", "eq."+tagKey)
	query.Set("limit", "1")
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(requestContext, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return "", err
	}
	setSupabaseAPIKey(req, cfg.SupabaseAPIKey)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return "", fmt.Errorf("Supabase returned HTTP %d for personal analysis", resp.StatusCode)
	}
	var records []dylanAnalysisRecord
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&records); err != nil {
		return "", fmt.Errorf("decode personal analysis: %w", err)
	}
	if len(records) == 0 {
		return "", nil
	}
	return strings.TrimSpace(records[0].AnalysisText), nil
}

func fetchUpdatePeriodAnalysis(requestContext context.Context, client *http.Client, cfg config, releaseDate string) (string, error) {
	endpoint, err := url.Parse(cfg.SupabaseURL + "/rest/v1/dylan_analysis")
	if err != nil {
		return "", err
	}
	query := endpoint.Query()
	query.Set("select", "analysis_text")
	query.Set("app_id", "eq."+strconv.Itoa(appID))
	query.Set("dashboard_page", "eq.updates")
	query.Set("tag_key", "is.null")
	query.Set("update_release_date", "eq."+releaseDate)
	query.Set("limit", "1")
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(requestContext, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return "", err
	}
	setSupabaseAPIKey(req, cfg.SupabaseAPIKey)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return "", fmt.Errorf("Supabase returned HTTP %d for update-period personal analysis", resp.StatusCode)
	}
	var records []dylanAnalysisRecord
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&records); err != nil {
		return "", fmt.Errorf("decode update-period personal analysis: %w", err)
	}
	if len(records) == 0 {
		return "", nil
	}
	return strings.TrimSpace(records[0].AnalysisText), nil
}

type lowInformationReviewRecord struct {
	RecommendationID string `json:"recommendation_id"`
	SteamReview      struct {
		VotedUp *bool `json:"voted_up"`
	} `json:"steam_reviews"`
}

func fetchLowInformationReviews(requestContext context.Context, client *http.Client, cfg config) (lowInformationReviewSet, error) {
	endpoint, err := url.Parse(cfg.SupabaseURL + "/rest/v1/steam_review_tag_assignments")
	if err != nil {
		return lowInformationReviewSet{}, err
	}
	query := endpoint.Query()
	query.Set("select", "recommendation_id,steam_reviews!inner(voted_up,language)")
	query.Set("app_id", "eq."+strconv.Itoa(appID))
	query.Set("tag_key", "eq.low_information")
	query.Set("steam_reviews.language", "eq.english")
	query.Set("order", "recommendation_id.asc")
	endpoint.RawQuery = query.Encode()

	excluded := lowInformationReviewSet{IDs: make(map[string]struct{})}
	const pageSize = 1000
	var start int64
	for {
		req, err := http.NewRequestWithContext(requestContext, http.MethodGet, endpoint.String(), nil)
		if err != nil {
			return lowInformationReviewSet{}, err
		}
		setSupabaseAPIKey(req, cfg.SupabaseAPIKey)
		req.Header.Set("Range-Unit", "items")
		req.Header.Set("Range", fmt.Sprintf("%d-%d", start, start+pageSize-1))

		resp, err := client.Do(req)
		if err != nil {
			return lowInformationReviewSet{}, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
			resp.Body.Close()
			return lowInformationReviewSet{}, fmt.Errorf("Supabase returned HTTP %d for low-information reviews", resp.StatusCode)
		}
		var records []lowInformationReviewRecord
		decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&records)
		resp.Body.Close()
		if decodeErr != nil {
			return lowInformationReviewSet{}, fmt.Errorf("decode low-information reviews: %w", decodeErr)
		}
		for _, record := range records {
			excluded.IDs[record.RecommendationID] = struct{}{}
			if record.SteamReview.VotedUp == nil {
				continue
			}
			if *record.SteamReview.VotedUp {
				excluded.PositiveCount++
			} else {
				excluded.NegativeCount++
			}
		}
		if len(records) < pageSize {
			break
		}
		start += int64(len(records))
	}
	return excluded, nil
}

func fetchTagSentiments(requestContext context.Context, client *http.Client, cfg config, tagKey string, excludedIDs map[string]struct{}) ([]tagSentiment, int64, error) {
	endpoint, err := url.Parse(cfg.SupabaseURL + "/rest/v1/steam_review_tag_assignments")
	if err != nil {
		return nil, 0, err
	}
	query := endpoint.Query()
	query.Set("select", "recommendation_id,aspect_sentiment,steam_reviews!inner(language)")
	query.Set("app_id", "eq."+strconv.Itoa(appID))
	query.Set("tag_key", "eq."+tagKey)
	query.Set("steam_reviews.language", "eq.english")
	query.Set("order", "recommendation_id.asc")
	endpoint.RawQuery = query.Encode()

	counts := map[string]int64{
		"positive": 0,
		"mixed":    0,
		"negative": 0,
		"neutral":  0,
		"unclear":  0,
	}
	const pageSize = 1000
	var start int64
	for {
		req, err := http.NewRequestWithContext(requestContext, http.MethodGet, endpoint.String(), nil)
		if err != nil {
			return nil, 0, err
		}
		setSupabaseAPIKey(req, cfg.SupabaseAPIKey)
		req.Header.Set("Range-Unit", "items")
		req.Header.Set("Range", fmt.Sprintf("%d-%d", start, start+pageSize-1))

		resp, err := client.Do(req)
		if err != nil {
			return nil, 0, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
			resp.Body.Close()
			return nil, 0, fmt.Errorf("Supabase returned HTTP %d for tag sentiment", resp.StatusCode)
		}
		var records []tagSentimentRecord
		decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&records)
		resp.Body.Close()
		if decodeErr != nil {
			return nil, 0, fmt.Errorf("decode tag sentiment: %w", decodeErr)
		}
		for _, record := range records {
			if _, excluded := excludedIDs[record.RecommendationID]; excluded {
				continue
			}
			if record.AspectSentiment == nil {
				counts["unspecified"]++
				continue
			}
			sentiment := *record.AspectSentiment
			if _, ok := counts[sentiment]; !ok {
				return nil, 0, fmt.Errorf("unexpected aspect sentiment %q for tag %q", sentiment, tagKey)
			}
			counts[sentiment]++
		}
		if len(records) < pageSize {
			break
		}
		start += int64(len(records))
	}

	var total int64
	for _, count := range counts {
		total += count
	}
	labels := []struct {
		Key      string
		Name     string
		CSSClass string
	}{
		{"positive", "Positive", "positive"},
		{"mixed", "Mixed", "mixed"},
		{"negative", "Negative", "negative"},
		{"neutral", "Neutral", "neutral"},
		{"unclear", "Unclear", "unclear"},
		{"unspecified", "Unspecified", "unspecified"},
	}
	items := make([]tagSentiment, 0, len(labels))
	for _, label := range labels {
		count := counts[label.Key]
		if label.Key == "unspecified" && count == 0 {
			continue
		}
		percent := float64(0)
		if total > 0 {
			percent = float64(count) * 100 / float64(total)
		}
		items = append(items, tagSentiment{
			Name:        label.Name,
			CSSClass:    label.CSSClass,
			Count:       formatCount(count),
			Raw:         count,
			PercentText: fmt.Sprintf("%.1f", percent),
			Percent:     int(math.Round(percent)),
		})
	}
	return items, total, nil
}

type tagCoverageReview struct {
	RecommendationID string  `json:"recommendation_id"`
	AspectSentiment  *string `json:"aspect_sentiment"`
	SteamReview      struct {
		VotedUp *bool `json:"voted_up"`
	} `json:"steam_reviews"`
}

func fetchTagCoverage(requestContext context.Context, client *http.Client, cfg config, tagKey string, excluded lowInformationReviewSet) (tagCoverage, error) {
	endpoint, err := url.Parse(cfg.SupabaseURL + "/rest/v1/steam_review_tag_assignments")
	if err != nil {
		return tagCoverage{}, err
	}
	query := endpoint.Query()
	query.Set("select", "recommendation_id,aspect_sentiment,steam_reviews!inner(voted_up)")
	query.Set("app_id", "eq."+strconv.Itoa(appID))
	query.Set("tag_key", "eq."+tagKey)
	query.Set("steam_reviews.language", "eq.english")
	query.Set("order", "recommendation_id.asc")
	endpoint.RawQuery = query.Encode()

	var taggedCounts [2]int64
	var unspecifiedCounts [2]int64
	sentimentCounts := [2]map[string]int64{
		make(map[string]int64, len(tagCoverageSentimentDefinitions)),
		make(map[string]int64, len(tagCoverageSentimentDefinitions)),
	}
	for _, definition := range tagCoverageSentimentDefinitions {
		sentimentCounts[0][definition.Key] = 0
		sentimentCounts[1][definition.Key] = 0
	}
	const pageSize = 1000
	var start int64
	for {
		req, err := http.NewRequestWithContext(requestContext, http.MethodGet, endpoint.String(), nil)
		if err != nil {
			return tagCoverage{}, err
		}
		setSupabaseAPIKey(req, cfg.SupabaseAPIKey)
		req.Header.Set("Range-Unit", "items")
		req.Header.Set("Range", fmt.Sprintf("%d-%d", start, start+pageSize-1))

		resp, err := client.Do(req)
		if err != nil {
			return tagCoverage{}, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
			resp.Body.Close()
			return tagCoverage{}, fmt.Errorf("Supabase returned HTTP %d for tag coverage", resp.StatusCode)
		}
		var records []tagCoverageReview
		decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&records)
		resp.Body.Close()
		if decodeErr != nil {
			return tagCoverage{}, fmt.Errorf("decode tag coverage: %w", decodeErr)
		}
		for _, record := range records {
			if _, isExcluded := excluded.IDs[record.RecommendationID]; isExcluded {
				continue
			}
			if record.SteamReview.VotedUp == nil {
				continue
			}
			group := 1
			if *record.SteamReview.VotedUp {
				group = 0
			}
			taggedCounts[group]++
			if record.AspectSentiment == nil {
				unspecifiedCounts[group]++
				continue
			}
			sentiment := strings.ToLower(strings.TrimSpace(*record.AspectSentiment))
			if _, ok := sentimentCounts[group][sentiment]; ok {
				sentimentCounts[group][sentiment]++
			} else {
				unspecifiedCounts[group]++
			}
		}
		if len(records) < pageSize {
			break
		}
		start += int64(len(records))
	}

	positive := true
	negative := false
	positiveTotal, err := fetchReviewCount(requestContext, client, cfg, "english", &positive)
	if err != nil {
		return tagCoverage{}, err
	}
	negativeTotal, err := fetchReviewCount(requestContext, client, cfg, "english", &negative)
	if err != nil {
		return tagCoverage{}, err
	}
	positiveTotal -= excluded.PositiveCount
	negativeTotal -= excluded.NegativeCount
	if positiveTotal < 0 {
		positiveTotal = 0
	}
	if negativeTotal < 0 {
		negativeTotal = 0
	}
	return tagCoverage{
		Positive: makeTagCoverageMetric(taggedCounts[0], positiveTotal, sentimentCounts[0], unspecifiedCounts[0]),
		Negative: makeTagCoverageMetric(taggedCounts[1], negativeTotal, sentimentCounts[1], unspecifiedCounts[1]),
	}, nil
}

func makeTagCoverageMetric(taggedCount, totalCount int64, counts map[string]int64, unspecifiedCount int64) tagCoverageMetric {
	percent := float64(0)
	if totalCount > 0 {
		percent = float64(taggedCount) * 100 / float64(totalCount)
	}
	sentiments := make([]tagSentiment, 0, len(tagCoverageSentimentDefinitions))
	for _, definition := range tagCoverageSentimentDefinitions {
		count := counts[definition.Key]
		sentimentPercent := float64(0)
		if taggedCount > 0 {
			sentimentPercent = float64(count) * 100 / float64(taggedCount)
		}
		sentiments = append(sentiments, tagSentiment{
			Name:        definition.Name,
			CSSClass:    definition.CSSClass,
			Count:       formatCount(count),
			Raw:         count,
			PercentText: fmt.Sprintf("%.1f", sentimentPercent),
			Percent:     int(math.Round(sentimentPercent)),
		})
	}
	return tagCoverageMetric{
		TaggedRaw:        taggedCount,
		TotalRaw:         totalCount,
		TaggedCount:      formatCount(taggedCount),
		TotalCount:       formatCount(totalCount),
		PercentText:      fmt.Sprintf("%.1f", percent),
		UnspecifiedRaw:   unspecifiedCount,
		UnspecifiedCount: formatCount(unspecifiedCount),
		Sentiments:       sentiments,
	}
}

func fetchReviewCount(requestContext context.Context, client *http.Client, cfg config, language string, votedUp *bool) (int64, error) {
	endpoint, err := url.Parse(cfg.SupabaseURL + "/rest/v1/steam_reviews")
	if err != nil {
		return 0, err
	}
	query := endpoint.Query()
	query.Set("select", "recommendation_id")
	query.Set("app_id", "eq."+strconv.Itoa(appID))
	if language == "english" {
		query.Set("language", "eq.english")
	}
	if votedUp != nil {
		query.Set("voted_up", "eq."+strconv.FormatBool(*votedUp))
	}
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(requestContext, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return 0, err
	}
	setSupabaseAPIKey(req, cfg.SupabaseAPIKey)
	req.Header.Set("Prefer", "count=exact")
	req.Header.Set("Range", "0-0")

	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return 0, fmt.Errorf("Supabase returned HTTP %d", resp.StatusCode)
	}
	_, _ = io.Copy(io.Discard, resp.Body)

	contentRange := resp.Header.Get("Content-Range")
	_, total, ok := strings.Cut(contentRange, "/")
	if !ok || total == "*" {
		return 0, fmt.Errorf("Supabase response did not include an exact count")
	}
	count, err := strconv.ParseInt(total, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse Supabase count %q: %w", total, err)
	}
	return count, nil
}
