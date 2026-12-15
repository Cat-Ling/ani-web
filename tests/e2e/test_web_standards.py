# SPDX-FileCopyrightText: 2026 ani-web contributors
# SPDX-License-Identifier: GPL-3.0-or-later

"""Automated browser Web Standards, Accessibility, Security, and E2E suite."""

import json
import os
import socket
import subprocess
import sys
import tempfile
import threading
import time
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from playwright.sync_api import sync_playwright


REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("127.0.0.1", 0))
        return int(s.getsockname()[1])


def make_mock_upstream():
    future_air_at = int(time.time()) + 5 * 86400

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, fmt, *args):
            return

        def _write_json(self, obj, status=200):
            data = json.dumps(obj).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

        def do_POST(self):
            length = int(self.headers.get("Content-Length", "0") or "0")
            raw = self.rfile.read(length) if length > 0 else b"{}"
            req = json.loads(raw.decode("utf-8") or "{}")
            q = req.get("query", "")
            vars_ = req.get("variables") or {}

            if "MediaTagCollection" in q:
                self._write_json({"data": {"MediaTagCollection": [{"name": "Isekai", "category": "Theme", "isAdult": False}]}})
                return

            if "airingSchedules" in q:
                self._write_json({
                    "data": {
                        "Page": {
                            "pageInfo": {"currentPage": 1, "hasNextPage": False},
                            "airingSchedules": [{
                                "episode": 3,
                                "airingAt": future_air_at,
                                "timeUntilAiring": 5 * 86400,
                                "media": {
                                    "id": 101,
                                    "idMal": 1001,
                                    "title": {"english": "Sample Heroic Show", "romaji": "Sample Heroic Show", "native": "サンプル"},
                                    "format": "TV",
                                    "status": "RELEASING",
                                    "episodes": 12,
                                    "averageScore": 84,
                                    "genres": ["Action", "Adventure"],
                                    "coverImage": {"extraLarge": "", "large": "", "color": "#f47521"},
                                    "nextAiringEpisode": {"episode": 3, "airingAt": future_air_at, "timeUntilAiring": 5 * 86400},
                                },
                            }],
                        }
                    }
                })
                return

            if "Media(id:" in q:
                mid = int(vars_.get("id") or 101)
                self._write_json({
                    "data": {
                        "Media": {
                            "id": mid,
                            "idMal": 1001,
                            "title": {"english": "Sample Heroic Show", "romaji": "Sample Heroic Show", "native": "サンプル"},
                            "description": "A test show for browser standards verification.",
                            "format": "TV",
                            "status": "RELEASING",
                            "episodes": 12,
                            "duration": 24,
                            "season": "FALL",
                            "seasonYear": 2026,
                            "averageScore": 84,
                            "genres": ["Action", "Adventure"],
                            "isAdult": False,
                            "coverImage": {"extraLarge": "", "large": "", "color": "#f47521"},
                            "bannerImage": "",
                            "nextAiringEpisode": {"episode": 3, "airingAt": future_air_at, "timeUntilAiring": 5 * 86400},
                            "studios": {"nodes": [{"name": "Test Studio"}]},
                            "relations": {"edges": []},
                            "recommendations": {"nodes": []},
                            "characters": {"edges": []},
                        }
                    }
                })
                return

            # Default catalog search / home queries
            media_item = {
                "id": 101,
                "idMal": 1001,
                "title": {"english": "Sample Heroic Show", "romaji": "Sample Heroic Show", "native": "サンプル"},
                "description": "A test show for browser standards verification.",
                "format": "TV",
                "status": "RELEASING",
                "episodes": 12,
                "season": "FALL",
                "seasonYear": 2026,
                "averageScore": 84,
                "genres": ["Action", "Adventure"],
                "isAdult": False,
                "coverImage": {"extraLarge": "", "large": "", "color": "#f47521"},
                "bannerImage": "",
                "nextAiringEpisode": {"episode": 3, "airingAt": future_air_at, "timeUntilAiring": 5 * 86400},
            }
            extra_items = [
                media_item,
                {
                    "id": 202,
                    "idMal": 2002,
                    "title": {"english": "Second Archive Show", "romaji": "Second Archive Show"},
                    "description": "Finished catalog item for scrolling and browse tests.",
                    "format": "TV",
                    "status": "FINISHED",
                    "episodes": 24,
                    "season": "WINTER",
                    "seasonYear": 2025,
                    "averageScore": 81,
                    "genres": ["Comedy"],
                    "isAdult": False,
                    "coverImage": {"extraLarge": "", "large": "", "color": "#2abdbb"},
                    "bannerImage": "",
                },
            ]
            self._write_json({
                "data": {
                    "Page": {
                        "pageInfo": {"currentPage": 1, "hasNextPage": False},
                        "media": extra_items,
                    }
                }
            })

        def do_GET(self):
            p = self.path.split("?", 1)[0]
            base = f"http://127.0.0.1:{self.server.server_address[1]}"
            if p.endswith("/play"):
                self._write_json({
                    "tracks": [{
                        "track": "sub",
                        "providers": [{
                            "provider": "kiwi",
                            "subtitles": [{
                                "language": "en",
                                "label": "English",
                                "file": f"{base}/sub.vtt",
                                "format": "vtt",
                                "default": True,
                            }],
                            "servers": [{
                                "server": "Server 1",
                                "streams": [{
                                    "url": f"{base}/master.m3u8",
                                    "format": "hls",
                                    "quality": "1080p",
                                }],
                            }],
                        }],
                    }]
                })
                return
            if p.endswith("/master.m3u8"):
                body = b"#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:6\n#EXTINF:6.0,\nseg0.ts\n#EXT-X-ENDLIST\n"
                self.send_response(200)
                self.send_header("Content-Type", "application/vnd.apple.mpegurl")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                return
            if p.endswith("/sub.vtt"):
                body = b"WEBVTT\n\n00:00:01.000 --> 00:00:03.000\nHello\n"
                self.send_response(200)
                self.send_header("Content-Type", "text/vtt")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
                return
            if p.endswith("/episodes"):
                self._write_json({
                    "data": [
                        {"episode_number": 1, "kind": "sub", "title": "Episode One", "aired_on": "2026-11-22", "duration_seconds": 1440},
                        {"episode_number": 2, "kind": "sub", "title": "Episode Two", "aired_on": "2026-11-29", "duration_seconds": 1440},
                        {"episode_number": 3, "kind": "sub", "title": "Upcoming Episode", "aired_on": "2099-01-01", "duration_seconds": 1440},
                    ]
                })
                return
            if "/api/v1/sources/" in p:
                self._write_json({
                    "streams": [{
                        "url": "https://cdn.example.invalid/master.m3u8",
                        "type": "hls",
                        "quality": "1080p",
                        "server": "kiwi",
                        "subtitles": [{"url": "https://cdn.example.invalid/en.vtt", "lang": "English"}],
                    }]
                })
                return
            if p == "/api/v1/anime" or "/api/v1/search" in p:
                self._write_json({
                    "data": [
                        {
                            "id": "show101",
                            "external_ids": {"anilist": ["101"]},
                            "title": {"english": "Sample Heroic Show", "romaji": "Sample Heroic Show"},
                            "format": "TV",
                        },
                        {
                            "id": "show202",
                            "external_ids": {"anilist": ["202"]},
                            "title": {"english": "Second Archive Show", "romaji": "Second Archive Show"},
                            "format": "TV",
                        },
                    ]
                })
                return
            if "/api/v1/anime/" in p:
                self._write_json({
                    "id": "show101",
                    "anilistId": 101,
                    "title": {"english": "Sample Heroic Show", "romaji": "Sample Heroic Show"},
                })
                return
            self._write_json({})

    srv = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    t = threading.Thread(target=srv.serve_forever, daemon=True)
    t.start()
    return srv


def assert_web_standards(page, route_label: str):
    report = page.evaluate("""() => {
      const ids = Array.from(document.querySelectorAll('[id]')).map((e) => e.id);
      const dupIds = ids.filter((id, idx) => ids.indexOf(id) !== idx);
      const h1s = document.querySelectorAll('h1');
      const noNameBtns = Array.from(document.querySelectorAll('button, a[href]'))
        .filter((el) => {
          const st = getComputedStyle(el);
          if (st.display === 'none' || st.visibility === 'hidden' || el.hidden) return false;
          const label = (el.getAttribute('aria-label') || el.getAttribute('title') || el.textContent || '').trim();
          return label.length === 0;
        })
        .map((el) => el.outerHTML.slice(0, 80));
      const unlabeledInputs = Array.from(document.querySelectorAll('input:not([hidden]), select:not([hidden]), textarea:not([hidden])'))
        .filter((el) => {
          const st = getComputedStyle(el);
          if (st.display === 'none' || st.visibility === 'hidden' || el.hidden) return false;
          if (el.getAttribute('aria-label') || el.getAttribute('aria-labelledby')) return false;
          const id = el.id;
          if (id && document.querySelector(`label[for="${CSS.escape(id)}"]`)) return false;
          return !el.closest('label');
        })
        .map((el) => el.outerHTML.slice(0, 80));
      return {
        lang: document.documentElement.lang,
        hasCharset: Boolean(document.querySelector('meta[charset]')),
        hasViewport: Boolean(document.querySelector('meta[name="viewport"]')),
        hasMain: Boolean(document.querySelector('main#app')),
        hasHeader: Boolean(document.querySelector('header')),
        hasNav: Boolean(document.querySelector('nav')),
        hasSkipLink: Boolean(document.querySelector('a.skip-link[href="#app"]')),
        h1Count: h1s.length,
        dupIds,
        noNameBtns,
        unlabeledInputs,
      };
    }""")
    assert report["lang"] == "en", f"{route_label}: html lang={report['lang']}"
    assert report["hasCharset"], f"{route_label}: missing <meta charset>"
    assert report["hasViewport"], f"{route_label}: missing viewport meta"
    assert report["hasMain"] and report["hasHeader"] and report["hasNav"], f"{route_label}: missing landmarks: {report}"
    assert report["hasSkipLink"], f"{route_label}: missing skip link"
    assert report["h1Count"] == 1, f"{route_label}: expected single H1, got {report['h1Count']}"
    assert not report["dupIds"], f"{route_label}: duplicate IDs found: {report['dupIds']}"
    assert not report["noNameBtns"], f"{route_label}: buttons/links missing accessible name: {report['noNameBtns']}"
    assert not report["unlabeledInputs"], f"{route_label}: form controls missing labels: {report['unlabeledInputs']}"


def run_suite():
    mock_up = make_mock_upstream()
    mock_url = f"http://127.0.0.1:{mock_up.server_address[1]}"
    app_port = free_port()
    base_url = f"http://127.0.0.1:{app_port}"

    with tempfile.TemporaryDirectory() as tmpdir:
        bin_path = os.path.join(tmpdir, "ani-web-test")
        subprocess.run(["go", "build", "-o", bin_path, "./cmd/ani-web"], cwd=REPO_ROOT, check=True)

        env = os.environ.copy()
        env.update({
            "ANI_WEB_LISTEN": f"127.0.0.1:{app_port}",
            "ANI_WEB_ANILIST_URL": mock_url,
            "ANI_WEB_MIRURO_BASE": mock_url,
            "ANI_WEB_SCHEDULE_BASE": mock_url,
            "ANI_WEB_POW": "0",
            "XDG_STATE_HOME": tmpdir,
            "ANI_WEB_STATE_DIR": tmpdir,
            "ANI_WEB_QUIET": "1",
        })
        proc = subprocess.Popen([bin_path, "--no-open"], cwd=REPO_ROOT, env=env)
        try:
            # Wait for /api/health
            for _ in range(40):
                try:
                    with urllib.request.urlopen(f"{base_url}/api/health", timeout=1) as r:
                        if r.status == 200:
                            break
                except Exception:
                    time.sleep(0.15)
            else:
                raise RuntimeError("ani-web test server failed to become healthy")

            # Verify HTTP security, gzip & cache headers
            req = urllib.request.Request(f"{base_url}/app.js?v=27", headers={"Accept-Encoding": "gzip"})
            with urllib.request.urlopen(req) as resp:
                hdrs = {k.lower(): v for k, v in resp.headers.items()}
                assert hdrs.get("content-encoding") == "gzip", f"app.js not gzipped: {hdrs}"
                assert "immutable" in hdrs.get("cache-control", ""), f"app.js Cache-Control: {hdrs}"
                assert hdrs.get("x-content-type-options") == "nosniff"
                assert "content-security-policy" in hdrs

            with urllib.request.urlopen(f"{base_url}/manifest.webmanifest?v=27") as mr:
                manifest = json.loads(mr.read().decode("utf-8"))
                assert manifest.get("name") and manifest.get("short_name") and manifest.get("start_url") == "/"
                assert len(manifest.get("icons", [])) >= 2

            with sync_playwright() as p:
                browser = p.chromium.launch(headless=True, args=["--no-sandbox"])
                try:
                    # 1. Desktop standards + clean URLs + Detail unreleased check + Watch in-place switch
                    ctx = browser.new_context(viewport={"width": 1280, "height": 800})
                    page = ctx.new_page()
                    page_errors = []
                    csp_errors = []
                    page.on("pageerror", lambda e: page_errors.append(str(e)))
                    page.on("console", lambda msg: csp_errors.append(msg.text) if "Content Security Policy" in msg.text else None)

                    page.goto(base_url, wait_until="networkidle")
                    page.wait_for_selector(".hero-title")
                    assert page.url.rstrip("/") == base_url, f"Expected clean URL on home, got {page.url}"
                    assert_web_standards(page, "Desktop Home")

                    # Check no .poster-hover-play on browse/poster cards
                    page.click('a[data-nav="browse"]')
                    page.wait_for_selector(".poster-card")
                    assert "/browse" in page.url
                    assert page.locator(".poster-card .poster-hover-play").count() == 0, "poster-card should not render play hover overlay"
                    assert_web_standards(page, "Desktop Browse")

                    # Open anime detail and verify EP 1..2 playable while EP 3 is greyed out (.is-unreleased)
                    page.goto(f"{base_url}/anime/miruro:show101?al=101&title=Sample+Heroic+Show", wait_until="networkidle")
                    page.wait_for_selector(".ep-tile")
                    assert page.locator(".ep-tile.is-unreleased").count() == 1, "EP 3 should be greyed out as .is-unreleased"
                    assert page.locator("div.ep-tile.is-unreleased[aria-disabled='true']").count() == 1, "Unreleased ep must not be an <a> link"
                    assert_web_standards(page, "Desktop Detail")

                    # Watch EP 1 -> check removed buttons absent, next enabled, EP 3 unreleased in sidebar,
                    # then switch EP 1 -> EP 2 in-place and confirm exact <video> DOM element persists!
                    page.click('a.ep-tile:has-text("EP 1")')
                    page.wait_for_selector("#player-host video.player-video")
                    assert page.locator("#w-al-sync").count() == 0, "#w-al-sync should be removed"
                    assert page.locator("#w-copy-url").count() == 0, "#w-copy-url should be removed"
                    assert page.locator(".sidebar-ep.is-unreleased").count() == 1, "Sidebar EP 3 should be unreleased"
                    page.wait_for_function("() => !document.getElementById('w-next')?.disabled")
                    assert page.locator("#w-next").is_enabled(), "EP 2 is released so #w-next should be enabled"
                    assert_web_standards(page, "Desktop Watch EP 1")

                    page.evaluate("() => { window.__testVideoNode = document.querySelector('#player-host video.player-video'); }")
                    page.click("#w-next")
                    page.wait_for_function("() => window.location.pathname.endsWith('/2')")
                    page.wait_for_function("() => Boolean(document.getElementById('w-next')?.disabled)")
                    same_video = page.evaluate("() => document.querySelector('#player-host video.player-video') === window.__testVideoNode")
                    assert same_video, "Episode transition destroyed <video> element instead of switching in-place (would exit fullscreen)"
                    assert page.locator("#w-next").is_disabled(), "#w-next must be disabled when next episode (EP 3) is unreleased"

                    # Schedule route standards check
                    page.goto(f"{base_url}/schedule", wait_until="networkidle")
                    page.wait_for_selector(".page-title")
                    assert_web_standards(page, "Desktop Schedule")

                    # 1b. Dynamic pagination (infinite scroll) + error recovery + resume on /browse
                    fail_page_3 = True

                    def handle_browse_route(route):
                        req_url = route.request.url
                        from urllib.parse import urlparse, parse_qs
                        qs = parse_qs(urlparse(req_url).query)
                        pg = int(qs.get("page", ["1"])[0])
                        if pg == 3 and fail_page_3:
                            route.fulfill(
                                status=502,
                                content_type="application/json",
                                body=json.dumps({"error": "upstream gateway blip"}),
                            )
                            return
                        items = [
                            {
                                "id": pg * 1000 + i,
                                "title": f"Paged Anime {pg}-{i}",
                                "format": "TV",
                                "season_year": 2026,
                                "average_score": 80,
                                "genres": ["Action"],
                                "is_adult": False,
                                "poster_url": "",
                            }
                            for i in range(1, 25)
                        ]
                        route.fulfill(
                            status=200,
                            content_type="application/json",
                            body=json.dumps({"results": items, "has_next_page": pg < 4}),
                        )

                    page.route("**/api/browse*", handle_browse_route)
                    page.goto(f"{base_url}/browse", wait_until="networkidle")
                    page.wait_for_function("() => document.querySelectorAll('#browse-grid .poster-card').length === 24")

                    # Scroll near bottom -> Page 2 loads automatically without clicking any button
                    page.evaluate("() => window.scrollTo(0, document.body.scrollHeight)")
                    page.wait_for_function("() => document.querySelectorAll('#browse-grid .poster-card').length === 48")
                    assert page.locator("#browse-more-wrap [data-pager-retry]").count() == 0

                    # Scroll near bottom -> Page 3 fails -> preserves 48 cards, shows error + Load More retry button
                    page.evaluate("() => window.scrollTo(0, document.body.scrollHeight)")
                    page.wait_for_selector("#browse-more-wrap [data-pager-retry]")
                    assert page.locator("#browse-grid .poster-card").count() == 48, "Failed append must preserve existing cards"
                    err_text = page.locator("#browse-more-wrap .pager-error-msg").inner_text()
                    assert "Could not load more" in err_text

                    # Recovery: clear failure, click Load More -> Page 3 loads (72 cards) & retry clears,
                    # then scrolling down automatically loads Page 4 (96 cards)
                    fail_page_3 = False
                    page.click("#browse-more-wrap [data-pager-retry]")
                    page.wait_for_function("() => document.querySelectorAll('#browse-grid .poster-card').length === 72")
                    page.wait_for_function("() => !document.querySelector('#browse-more-wrap [data-pager-retry]')")

                    page.evaluate("() => window.scrollTo(0, document.body.scrollHeight)")
                    page.wait_for_function("() => document.querySelectorAll('#browse-grid .poster-card').length === 96")
                    page.wait_for_function("() => document.querySelector('#browse-more-wrap .pager-end')?.textContent.includes('96')")
                    page.unroute("**/api/browse*")
                    ctx.close()

                    # 2. Mobile touch-select, outside-tap clear, & mobile standards
                    mctx = browser.new_context(viewport={"width": 390, "height": 844}, has_touch=True, is_mobile=True)
                    mpage = mctx.new_page()
                    mpage.on("pageerror", lambda e: page_errors.append(str(e)))
                    mpage.goto(f"{base_url}/browse", wait_until="networkidle")
                    mpage.wait_for_selector(".poster-card")
                    assert_web_standards(mpage, "Mobile Browse")

                    card = mpage.locator(".poster-card").first
                    box = card.bounding_box()
                    assert box is not None
                    # First tap selects without navigating
                    mpage.touchscreen.tap(box["x"] + box["width"] / 2, box["y"] + box["height"] / 2)
                    assert "is-touch-selected" in (card.get_attribute("class") or ""), "First mobile tap should select card"
                    assert "/browse" in mpage.url, "First mobile tap should not navigate"

                    # Tapping a second card switches selection cleanly without leaving inset box-shadow or focus on card 1
                    card2 = mpage.locator(".poster-card").nth(1)
                    box2 = card2.bounding_box()
                    assert box2 is not None
                    mpage.touchscreen.tap(box2["x"] + box2["width"] / 2, box2["y"] + box2["height"] / 2)
                    assert "is-touch-selected" not in (card.get_attribute("class") or ""), "Card 1 must deselect when Card 2 is tapped"
                    assert "is-touch-selected" in (card2.get_attribute("class") or ""), "Card 2 must become touch-selected"
                    card1_ok = mpage.evaluate("""() => {
                        const cards = document.querySelectorAll('.poster-card');
                        const c1 = cards[0];
                        const c2 = cards[1];
                        const frame = c1.querySelector('.poster-frame');
                        const frame2 = c2.querySelector('.poster-frame');
                        const img2 = frame2.querySelector('img');
                        const bs = getComputedStyle(frame).boxShadow || '';
                        const focused = document.activeElement === c1 || c1.contains(document.activeElement);
                        return {
                            hasInset: bs.includes('inset'),
                            focused,
                            selFrameTransform: getComputedStyle(frame2).transform,
                            selImgTransform: img2 ? getComputedStyle(img2).transform : 'none',
                        };
                    }""")
                    assert not card1_ok["hasInset"], "Unselected card .poster-frame must not flip to inset box-shadow"
                    assert not card1_ok["focused"], "Previously selected card must not retain stale focus"
                    assert card1_ok["selFrameTransform"] == "none", f"Touch-selected .poster-frame must not apply transform, got {card1_ok['selFrameTransform']}"
                    assert card1_ok["selImgTransform"] == "none", f"Touch-selected img must not apply transform, got {card1_ok['selImgTransform']}"

                    # Outside tap clears selection
                    mpage.touchscreen.tap(10, 80)
                    assert "is-touch-selected" not in (card2.get_attribute("class") or ""), "Outside tap should clear selection"

                    # Tap twice opens Anime Detail
                    mpage.touchscreen.tap(box["x"] + box["width"] / 2, box["y"] + box["height"] / 2)
                    assert "is-touch-selected" in (card.get_attribute("class") or "")
                    mpage.touchscreen.tap(box["x"] + box["width"] / 2, box["y"] + box["height"] / 2)
                    mpage.wait_for_function("() => window.location.pathname.startsWith('/anime/')")
                    mctx.close()

                    assert not page_errors, f"Uncaught JS page errors: {page_errors}"
                    assert not csp_errors, f"CSP console violations: {csp_errors}"
                finally:
                    browser.close()
        finally:
            proc.terminate()
            proc.wait(timeout=5)
            mock_up.shutdown()

    print("PLAYWRIGHT_WEB_STANDARDS_AND_E2E_PASSED")


if __name__ == "__main__":
    try:
        run_suite()
    except Exception as exc:
        print(f"E2E FAILED: {exc}", file=sys.stderr)
        sys.exit(1)
