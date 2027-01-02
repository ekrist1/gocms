package components_test

import (
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"

	"example/bootstrap"
)

func site(t *testing.T, sdk string) *laraveltest.Client {
	t.Helper()
	client := laraveltest.New(t, bootstrap.Options(),
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "CMS_ASSET_DISK": "public", "CMS_UI_SDK": sdk}),
		laraveltest.RefreshDatabase, laraveltest.FakeDisk("public")).WithoutRedirects()
	client.Seed("components:demo")
	client.Seed("components:demo") // twice does no harm
	return client
}

const page = "/examples/ui-components"

func TestComponents(t *testing.T) {
	client := site(t, "true")
	client.Get(page).AssertOK().AssertSee("https://ui-sdk.dev/web.js").
		AssertSee(`<ui-accordion-item value="2">`).AssertSee("Where is the HTML?").
		AssertSee(`aria-label="Who does what"`).AssertSee(`<ui-tabs-panel value="1">`).
		AssertSee(`alt="Evening over the hills"`).AssertSee("srcset=").
		AssertSee(`<ui-rating name="score" required>`)

	send := func(topic, score string) url.Values { return url.Values{"topic": {topic}, "score": {score}} }
	client.Post("/examples/feedback", send("Design", "4")).AssertOK().AssertSee("You gave 4 of 5 for “Design”")
	client.Post("/examples/feedback", send("Nonsense", "9")).AssertInvalid("topic", "score")
	client.Post("/examples/feedback", send("Design", "9")).AssertInvalid("score")
	client.Get(page).AssertOK().AssertSee(`default-value="Design"`).AssertSee(`role="alert"`)
}

func TestWithoutUISDK(t *testing.T) {
	client := site(t, "false")
	client.Get(page).AssertOK().AssertDontSee("ui-sdk.dev").AssertDontSee("<ui-tabs").AssertDontSee("<ui-rating").
		AssertSee("UI-SDK is turned off").AssertSee("<h3>Editors</h3>").AssertSee(`<select name="topic"`).AssertSee("In resources/views/sets/faq.html")
	client.Get(page).AssertDontSee("<ui-accordion").AssertSee("<h3>Where is the HTML?</h3>")

	// what was right is kept when the rest is rejected
	client.Post("/examples/feedback", url.Values{"topic": {"Design"}, "score": {"9"}}).AssertInvalid("score")
	client.Get(page).AssertOK().AssertSee("<option selected>Design</option>").AssertSee(`name="score" value="9"`)
}
