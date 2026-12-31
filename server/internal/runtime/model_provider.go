package runtime

import (
	"context"
	"net/http"

	"fmt"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"

	"uniworker/internal/config"
	"uniworker/internal/db"
)

func BuildChatModel(ctx context.Context, cfg *config.Config, emp *db.Employee, store *db.Store) (model.ToolCallingChatModel, string, error) {
	apiKey := cfg.LLMAPIKey
	baseURL := cfg.LLMBaseURL
	modelName := emp.Model
	if modelName == "" {
		modelName = cfg.LLMDefaultModel
	}
	if store != nil {
		if k := store.GetSecretSetting(ctx, "llm_api_key"); k != "" {
			apiKey = k
		}
		if u := store.GetSetting(ctx, "llm_base_url"); u != "" {
			baseURL = u
		}
		if m := store.GetSetting(ctx, "llm_model"); modelName == "" && m != "" {
			modelName = m
		}
	}
	if apiKey != "" && baseURL != "" && modelName != "" {
		cm, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
			HTTPClient: &http.Client{Transport: modelTransport{base: http.DefaultTransport}},
			APIKey:     apiKey,
			BaseURL:    baseURL,
			Model:      modelName,
		})
		if err != nil {
			return nil, "", fmt.Errorf("init eino openai chatmodel: %w", err)
		}
		return cm, "openai_live", nil
	}
	return nil, "unconfigured", fmt.Errorf("请先在模型设置中配置服务地址、模型名称和 API Key")
}
