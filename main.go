package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/joho/godotenv"
	"github.com/thessem/zap-prettyconsole"
	"go.uber.org/zap"
)

func main() {
	/** local development */
	if "" == os.Getenv("ENV") {
		godotenv.Load(".env")
	}

	/** logger */
	logger, err := zap.NewProduction()
	if err != nil {
		panic(err)
	}

	if os.Getenv("ENV") != "production" {
		logger = prettyconsole.NewLogger(zap.DebugLevel)
	}

	defer logger.Sync()

	logger = logger.With(
		zap.String("service", os.Getenv("SERVICE")),
		zap.String("version", os.Getenv("VERSION")),
	)

	/** fiber */
	app := fiber.New(fiber.Config{
		DisableStartupMessage: true,
	})

	app.Get("/", func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"service": os.Getenv("SERVICE"),
			"version": os.Getenv("VERSION"),
		})
	})

	httpClient := &http.Client{Timeout: 10 * time.Second}

	/** GET /youtube?id=UC... or /youtube?handle=@name */
	app.Get("/youtube", func(c *fiber.Ctx) error {
		query := url.Values{}
		query.Set("part", "snippet,statistics,brandingSettings")
		query.Set("key", os.Getenv("GOOGLE_API"))
		query.Set("id", os.Getenv("YOUTUBE_ID"))

		request, err := http.NewRequestWithContext(c.UserContext(), http.MethodGet,
			"https://www.googleapis.com/youtube/v3/channels?"+query.Encode(), nil)
		if err != nil {
			logger.Error("failed to create http request", zap.Error(err))
			return c.SendStatus(fiber.StatusInternalServerError)
		}
		request.Header.Set("Accept", "application/json")

		response, err := httpClient.Do(request)
		if err != nil {
			/** drop the url from the error, it contains the api key */
			var urlErr *url.Error
			if errors.As(err, &urlErr) {
				err = urlErr.Err
			}
			logger.Error("failed to call youtube api", zap.Error(err))
			return c.SendStatus(fiber.StatusBadGateway)
		}
		defer response.Body.Close()

		body, err := io.ReadAll(response.Body)
		if err != nil {
			logger.Error("failed to read youtube api response", zap.Error(err))
			return c.SendStatus(fiber.StatusBadGateway)
		}

		if response.StatusCode != http.StatusOK {
			logger.Error("youtube api returned an error",
				zap.Int("status", response.StatusCode),
				zap.ByteString("body", body))
			return c.SendStatus(fiber.StatusBadGateway)
		}

		var result struct {
			Items []json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			logger.Error("failed to decode youtube api response", zap.Error(err))
			return c.SendStatus(fiber.StatusBadGateway)
		}

		if len(result.Items) == 0 {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "channel not found",
			})
		}

		c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
		return c.Status(fiber.StatusOK).Send(result.Items[0])
	})

	/** GET /instagram */
	app.Get("/instagram", func(c *fiber.Ctx) error {
		query := url.Values{}
		query.Set("fields", "id,username,name,biography,website,profile_picture_url,followers_count,follows_count,media_count")
		query.Set("access_token", os.Getenv("INSTAGRAM_TOKEN"))

		request, err := http.NewRequestWithContext(c.UserContext(), http.MethodGet,
			"https://graph.facebook.com/v26.0/"+url.PathEscape(os.Getenv("INSTAGRAM_ID"))+"?"+query.Encode(), nil)
		if err != nil {
			logger.Error("failed to create http request", zap.Error(err))
			return c.SendStatus(fiber.StatusInternalServerError)
		}
		request.Header.Set("Accept", "application/json")

		response, err := httpClient.Do(request)
		if err != nil {
			/** drop the url from the error, it contains the access token */
			var urlErr *url.Error
			if errors.As(err, &urlErr) {
				err = urlErr.Err
			}
			logger.Error("failed to call instagram api", zap.Error(err))
			return c.SendStatus(fiber.StatusBadGateway)
		}
		defer response.Body.Close()

		body, err := io.ReadAll(response.Body)
		if err != nil {
			logger.Error("failed to read instagram api response", zap.Error(err))
			return c.SendStatus(fiber.StatusBadGateway)
		}

		if response.StatusCode != http.StatusOK {
			logger.Error("instagram api returned an error",
				zap.Int("status", response.StatusCode),
				zap.ByteString("body", body))
			return c.SendStatus(fiber.StatusBadGateway)
		}

		c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
		return c.Status(fiber.StatusOK).Send(body)
	})

	port := "3000"
	if os.Getenv("PORT") != "" {
		port = os.Getenv("PORT")
	}

	logger.Info("Starting server", zap.String("address", ":"+port))
	if err := app.Listen(":" + port); err != nil {
		logger.Fatal("Failed to start server", zap.Error(err))
		os.Exit(1)
	}
}
