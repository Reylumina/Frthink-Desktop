package narrative

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestExtractFirstJSONObject(t *testing.T) {
	raw := "思考 {not json} 然后 {\"facts\":[{\"value\":\"a } b\"}],\"ok\":true} 尾巴"
	got, ok := ExtractFirstJSONObject(raw)
	if !ok || got != `{"facts":[{"value":"a } b"}],"ok":true}` {
		t.Fatalf("got = %q, ok = %v", got, ok)
	}
	if _, ok := ExtractFirstJSONObject("no object"); ok {
		t.Fatal("accepted a reply without JSON")
	}
}

func TestParseDeltaGroundedAndInferred(t *testing.T) {
	excerpt := "某人走上栈桥。\n他把锈锚藏进石缝。"
	raw := `{
		"todo":["继续写"],
		"new_entities":[{"name":"某人","kind":"character","identity":"守夜人","quote":"某人走上栈桥"}],
		"facts":[
			{"entity_id":"某人","attribute":"location","value":"栈桥","quote":"栈桥"},
			{"entity_id":"某人","attribute":"goal","value":"找船"}
		],
		"beliefs":[{"character_id":"某人","topic":"锚","believed_truth":"锚在城外","knows_secret":false,"quote":"锈锚藏进石缝"}],
		"threads":[{"thread_id":"t1","action":"plant","goal":"锈锚","quote":"锈锚藏进石缝"}],
		"scene_card":"栈桥夜"
	}`
	result, err := ParseDelta(raw, excerpt, "n1", 0, 100, nil, models.DateFromMillis(1000))
	if err != nil {
		t.Fatal(err)
	}
	if result.DroppedSpeculative != 1 {
		t.Fatalf("dropped = %d", result.DroppedSpeculative)
	}
	if len(result.Delta.EntityPageUpserts) != 1 || result.Delta.EntityPageUpserts[0].Name != "某人" {
		t.Fatalf("entities = %+v", result.Delta.EntityPageUpserts)
	}
	if len(result.Delta.FactEvents) != 2 {
		t.Fatalf("facts = %+v", result.Delta.FactEvents)
	}
	if result.Delta.FactEvents[0].Authority != AuthorityCanon || result.Delta.FactEvents[1].Authority != AuthorityInferred {
		t.Fatalf("authority = %+v", result.Delta.FactEvents)
	}
	if result.Delta.FactEvents[0].QuoteAnchor == nil || result.Delta.FactEvents[0].QuoteAnchor.UTF16Start != 104 {
		t.Fatalf("anchor = %+v", result.Delta.FactEvents[0].QuoteAnchor)
	}
	if result.UngroundedFacts != 1 {
		t.Fatalf("ungrounded = %d", result.UngroundedFacts)
	}
	if len(result.Delta.ThreadEvents) != 1 || result.Delta.ThreadEvents[0].Kind != ThreadPlant {
		t.Fatalf("threads = %+v", result.Delta.ThreadEvents)
	}
	if result.Delta.PyramidPatch == nil || result.Delta.PyramidPatch.AddedRecentSceneCards[0] != "栈桥夜" {
		t.Fatalf("pyramid = %+v", result.Delta.PyramidPatch)
	}
}

func TestParseDeltaRejectsBadStructure(t *testing.T) {
	if _, err := ParseDelta("no json", "text", "n1", 0, 0, nil, models.Now()); err == nil {
		t.Fatal("missing JSON was accepted")
	}
	if _, err := ParseDelta(`{"unexpected":true}`, "text", "n1", 0, 0, nil, models.Now()); err == nil {
		t.Fatal("missing allowed keys was accepted")
	}
	if _, err := ParseDelta(`{"todo":["x"]}`, "text", "n1", 0, 0, nil, models.Now()); err != nil {
		if !strings.Contains(err.Error(), "JSON") && !strings.Contains(err.Error(), "结构") {
			t.Fatal(err)
		}
	}
}

func TestBuildExtractionMessages(t *testing.T) {
	messages := BuildExtractionMessages("正文", []EntityPage{NewEntityPage("c1", EntityCharacter, "某人")}, nil)
	if len(messages) != 2 || messages[0].Role != "system" || !strings.Contains(messages[1].Content, "c1") {
		t.Fatalf("messages = %+v", messages)
	}
}
