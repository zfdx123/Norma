package llm

import (
	"encoding/json"
	"strings"
	"testing"
)

// 图片块必须真的出现在三家 wire 格式里，且形状是各自 API 能接受的：
//   - Anthropic: {"type":"image","source":{"type":"base64","media_type":..,"data":..}}
//   - OpenAI Chat: content 数组里的 {"type":"image_url","image_url":{"url":"data:.."}}
//   - OpenAI Responses: content 数组里的 {"type":"input_image","image_url":"data:.."}
//   - 工具结果里的图片：Anthropic 留在 tool_result.content；OpenAI 必须另起一条
//     user 消息（role:tool 的 content 只能是字符串）。
const testImageB64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAFAAH/q842iQAAAABJRU5ErkJggg=="

func withImageMessages() []Message {
	return []Message{
		{Role: RoleUser, Content: []ContentBlock{
			TextBlock("帮我看这张验证码"),
			ImageBlock("image/png", testImageB64),
		}},
	}
}

func TestImageBlockWireShapes(t *testing.T) {
	// Anthropic 直接把 Message 序列化上去。
	raw, err := json.Marshal(withImageMessages()[0])
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var anthropic struct {
		Content []struct {
			Type   string `json:"type"`
			Source *struct {
				Type      string `json:"type"`
				MediaType string `json:"media_type"`
				Data      string `json:"data"`
			} `json:"source"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &anthropic); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	var sawAnthropicImage bool
	for _, c := range anthropic.Content {
		if c.Type == "image" && c.Source != nil && c.Source.Data == testImageB64 && c.Source.Type == "base64" {
			sawAnthropicImage = true
			if c.Source.MediaType != "image/png" {
				t.Fatalf("anthropic media_type=%q", c.Source.MediaType)
			}
		}
	}
	if !sawAnthropicImage {
		t.Fatalf("anthropic 线格式缺图片块: %s", raw)
	}

	// OpenAI Chat Completions：content 必须是数组，图片是 data URL。
	msgs := toOpenAIMessages("", withImageMessages())
	if len(msgs) != 1 || len(msgs[0].Parts) == 0 {
		t.Fatalf("openai parts 未生成: %+v", msgs)
	}
	oaRaw, err := json.Marshal(msgs[0])
	if err != nil {
		t.Fatalf("openai marshal: %v", err)
	}
	var oaBody struct {
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			ImageURL *struct {
				URL string `json:"url"`
			} `json:"image_url"`
		} `json:"content"`
	}
	if err := json.Unmarshal(oaRaw, &oaBody); err != nil {
		t.Fatalf("openai 内容不是数组（%v）: %s", err, oaRaw)
	}
	var sawOAImage bool
	for _, c := range oaBody.Content {
		if c.Type == "image_url" && c.ImageURL != nil && strings.HasPrefix(c.ImageURL.URL, "data:image/png;base64,") {
			sawOAImage = true
		}
	}
	if !sawOAImage {
		t.Fatalf("openai 线格式缺图片: %s", oaRaw)
	}

	// Responses API：input_image + 字符串 image_url。
	items := toResponsesInput(withImageMessages())
	if len(items) == 0 || len(items[0].Parts) == 0 {
		t.Fatalf("responses parts 未生成: %+v", items)
	}
	orRaw, err := json.Marshal(items[0])
	if err != nil {
		t.Fatalf("responses marshal: %v", err)
	}
	var orBody struct {
		Content []struct {
			Type     string `json:"type"`
			ImageURL string `json:"image_url"`
		} `json:"content"`
	}
	if err := json.Unmarshal(orRaw, &orBody); err != nil {
		t.Fatalf("responses 内容不是数组（%v）: %s", err, orRaw)
	}
	var sawORImage bool
	for _, c := range orBody.Content {
		if c.Type == "input_image" && strings.HasPrefix(c.ImageURL, "data:image/png;base64,") {
			sawORImage = true
		}
	}
	if !sawORImage {
		t.Fatalf("responses 线格式缺图片: %s", orRaw)
	}
}

// 工具结果里的图片：Anthropic 留在 tool_result；OpenAI 另起 user 消息，
// 且 role:tool 必须紧随其后保持配对合法。
func TestToolResultImagesPlacement(t *testing.T) {
	msgs := []Message{
		{Role: RoleAssistant, Content: []ContentBlock{{
			Type: BlockToolUse, ID: "toolu_1", Name: "screenshot", Input: json.RawMessage(`{}`),
		}}},
		{Role: RoleUser, Content: []ContentBlock{
			ToolResultWithImages("toolu_1", "已截图", []ImageSource{{Type: "base64", MediaType: "image/png", Data: testImageB64}}, false),
		}},
	}

	// Anthropic：图片嵌在 tool_result.content 里。
	raw, err := json.Marshal(msgs[1])
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"type":"image"`) || !strings.Contains(string(raw), `"tool_use_id":"toolu_1"`) {
		t.Fatalf("anthropic tool_result 未带图片: %s", raw)
	}

	// OpenAI：tool 消息保持字符串，图片跟在后面的 user 消息里。
	out := toOpenAIMessages("", msgs)
	var toolIdx, imageIdx = -1, -1
	for i, m := range out {
		if m.Role == "tool" {
			if len(m.Parts) != 0 {
				t.Fatalf("role:tool 不应带 parts: %+v", m)
			}
			toolIdx = i
		}
		if m.Role == "user" && len(m.Parts) > 0 {
			imageIdx = i
		}
	}
	if toolIdx < 0 || imageIdx < 0 {
		t.Fatalf("openai 未生成 tool+图片消息: %+v", out)
	}
	if imageIdx != toolIdx+1 {
		t.Fatalf("图片消息应紧跟在 role:tool 之后（tool=%d image=%d）", toolIdx, imageIdx)
	}
}
