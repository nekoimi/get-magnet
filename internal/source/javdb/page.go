package javdb

import "github.com/nekoimi/get-magnet/internal/browser"

func rules(detail bool) browser.Rules {
	selector := ".movie-list>div>a.box, .movie-list .empty, .movie-list .no-results"
	if detail {
		selector = "#magnets-content .item a, #magnets-content .empty"
	}
	return browser.Rules{Selector: selector, State: pageState, Confirm: confirmAge}
}

// JavDB includes hidden login forms on ordinary list and detail pages.
// Check rendered visibility before treating a password input as a login prompt.
const pageState = `(content) => {
	if (document.readyState === "loading") return false;
	if (/\bplease\s+take\s+a\s+rest\b/i.test(document.body?.innerText || "")) return "limited";
	const prompts = document.querySelectorAll('input[type=password], .rucaptcha-image, #challenge-running');
	if (Array.from(prompts).some(el => el.getClientRects().length &&
			el.checkVisibility({visibilityProperty: true, opacityProperty: true}))) return "manual";
	if (document.querySelector('.over18-modal.is-active')) return "age";
	return document.querySelector(content) ? "ready" : false;
}`

// Only follow the site's own affirmative link on an expected collection page.
// Never synthesize a URL or modify the profile's cookies.
const confirmAge = `(() => {
	if (location.origin !== "https://javdb.com" ||
		(!new RegExp("` + listPattern + `").test(location.pathname) &&
		 !/^\/(actors|series|v)\/[a-zA-Z0-9_-]+\/?$/.test(location.pathname))) return false;
	if ((` + pageState + `)("html") !== "age") return false;
	const links = document.querySelectorAll(".over18-modal.is-active a.button.is-success.is-large[href]");
	if (links.length !== 1) return false;
	const link = links[0];
	if (!link.getClientRects().length || !link.checkVisibility({visibilityProperty:true, opacityProperty:true}) ||
		link.matches('[aria-disabled=true], .is-disabled, [disabled]') || (link.target && link.target !== "_self")) return false;
	const url = new URL(link.href);
	const label = link.textContent.replace(/[\s,.，。]/g, "").toLowerCase();
	if (url.origin !== location.origin || url.pathname !== "/over18" ||
		url.searchParams.getAll("respond").join(",") !== "1" ||
		!["yesiam", "是我已满18岁", "是我已滿18歲"].includes(label)) return false;
	link.click();
	return true;
})()`
