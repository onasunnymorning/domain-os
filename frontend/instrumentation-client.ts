import posthog from "posthog-js";
import { getPostHogToken } from "@/lib/env";
import { maskRecordedRequest } from "@/lib/explore/privacy";

// NODE_ENV stays on process.env — it is a build-time constant, not runtime config.
const token = getPostHogToken();

// The token now resolves at runtime, so it can legitimately be absent
// (e.g. local dev without analytics). Initialising with an empty token
// makes posthog-js throw on every capture.
if (token) {
  posthog.init(token, {
    api_host: "/ingest",
    ui_host: "https://us.posthog.com",
    defaults: "2026-01-30",
    capture_exceptions: true,
    // Explore's search sends what a visitor typed as `q` to the Explore API
    // (ADR 0029: a search is never logged or stored). Session replay can
    // record network requests; a request to that API is recorded without
    // its query or its bodies. Setting a mask replaces posthog-js's own
    // scrubbing of bodies, so maskRecordedRequest does that for every other
    // request too. The page itself never has the search in its address, and
    // the form and results carry `ph-no-capture`.
    session_recording: {
      maskCapturedNetworkRequestFn: maskRecordedRequest,
    },
    debug: process.env.NODE_ENV === "development",
  });
}
