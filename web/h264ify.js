// h264ify.js — force H.264 on the Pi 4 (YouTube, Jellyfin, …).
//
// The Pi 4 (VideoCore VI) has HARDWARE decoders for H.264 (<=1080p) and HEVC,
// but NONE for VP8/VP9/AV1 — Google's codecs. YouTube defaults to VP9, which the
// Pi then software-decodes and drops ~1/3 of frames; a Jellyfin server would
// likewise transcode to VP9/AV1 if the browser advertised support. This shim
// hides VP8/VP9/AV1 from the page's capability probes so the app negotiates
// H.264 instead, which the Pi's real hardware decoder handles.
//
// Injected via Page.addScriptToEvaluateOnNewDocument (document-start, MAIN
// world, before any page script runs). NOT hostname-scoped: the daemon controls
// scope by only injecting it for H264-flagged apps (youtube, jellyfin) and
// removing it on every other launch and on HOME — DRM/desktop tiles never get
// it. The idempotency guard below stops double-application on SPA navigations.
(function () {
  if (window.__pitvH264) return;
  window.__pitvH264 = true;

  // Block VP8 ("vp8"/"vp08"), VP9 ("vp9"/"vp09"), AV1 ("av01"/"av1"). Leave
  // H.264 ("avc1"/"h264") and audio alone.
  var BLOCK = /vp0?[89]|av01|av1/i;

  // 1) MediaSource.isTypeSupported — the main MSE codec gate YouTube checks.
  if (window.MediaSource && MediaSource.isTypeSupported) {
    var mse = MediaSource.isTypeSupported.bind(MediaSource);
    MediaSource.isTypeSupported = function (t) { return BLOCK.test(String(t)) ? false : mse(t); };
  }

  // 2) HTMLMediaElement.canPlayType — the legacy element-level probe.
  if (window.HTMLMediaElement && HTMLMediaElement.prototype.canPlayType) {
    var cpt = HTMLMediaElement.prototype.canPlayType;
    HTMLMediaElement.prototype.canPlayType = function (t) { return BLOCK.test(String(t)) ? '' : cpt.call(this, t); };
  }

  // 3) navigator.mediaCapabilities.decodingInfo — the modern async probe.
  if (navigator.mediaCapabilities && navigator.mediaCapabilities.decodingInfo) {
    var di = navigator.mediaCapabilities.decodingInfo.bind(navigator.mediaCapabilities);
    navigator.mediaCapabilities.decodingInfo = function (cfg) {
      try {
        var ct = cfg && cfg.video && cfg.video.contentType;
        if (ct && BLOCK.test(String(ct))) {
          return Promise.resolve({ supported: false, smooth: false, powerEfficient: false });
        }
      } catch (e) { }
      return di(cfg);
    };
  }
})();
