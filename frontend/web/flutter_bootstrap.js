// The page's loader. Flutter's default one (used when this file is absent)
// registers a service worker; this one doesn't, as the store page has no
// offline mode (D4, D28 in plans/first-workflow-skeleton.md).
{{flutter_js}}
{{flutter_build_config}}

_flutter.loader.load({
  config: {
    // Flutter's web engine fetches fonts for characters its bundled ones
    // lack (other scripts, emoji) from fonts.gstatic.com unless told
    // otherwise. The page makes no request to another host, so it asks the
    // store, which has none: such characters show as boxes.
    fontFallbackBaseUrl: "fonts-fallback/",
  },
});
