/*
 * Copyright (c) 2020 The Webpb Authors, All Rights Reserved.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     https://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * https://github.com/jinganix/webpb
 */

package io.github.jinganix.webpb.commons;

import java.util.ArrayList;
import java.util.List;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Group of {@link UrlSegment} captured from url. */
public class SegmentGroup {

  private static final String KEY = "key";

  private static final String VALUE = "value";

  // Exclude '}' as well as '/' so adjacent placeholders in one segment
  // ({a}{b}, {name}.{ext}) match as two placeholders instead of one
  // greedy match. Mirrors the Go commons path pattern.
  private static final Pattern PATH_PATTERN = Pattern.compile("(?<value>\\{[^}/]+})");

  // Key allows an empty key (?={v} flag-style placeholder) and keys outside
  // [\w.-] such as ids[]; the `*` plus required `=` keeps plain flag
  // segments (?debug) parsing as key-less literals. The value allows '/'
  // so literal values like ?format=text/plain stay one segment instead of
  // splitting into extra flag segments. Mirrors the Go commons query
  // pattern in plugin/internal/commons.
  private static final Pattern QUERY_PATTERN =
      Pattern.compile("((?<key>[^\\s/?&={}]*)=)?(?<value>[^?&]+)&?");

  private final List<UrlSegment> pathSegments = new ArrayList<>();

  private String suffix = "";

  private final List<UrlSegment> querySegments = new ArrayList<>();

  private final List<UrlSegment> segments = new ArrayList<>();

  /** Constructor. */
  public SegmentGroup() {}

  /**
   * Static creator.
   *
   * @param url request url
   * @return Params group
   */
  public static SegmentGroup of(String url) {
    SegmentGroup group = new SegmentGroup();
    if (url == null || url.isEmpty()) {
      return group;
    }
    // A raw '#' starts the URL fragment, which HTTP clients never send
    // to the server: a template carrying one (/x/{id}#frag) can never
    // match. Literal '#' must be percent-encoded as %23. Mirrors the Go
    // commons check in plugin/internal/commons.
    // Control characters can never appear raw in a URL: WebpbUtils
    // .isValidPath rejects them while TS/Go would emit them verbatim
    // into the request line. Reject at parse time like fragments.
    for (int i = 0; i < url.length(); i++) {
      if (url.charAt(i) < 0x20 || url.charAt(i) == 0x7f) {
        throw new IllegalArgumentException("control character in path template \"" + url + "\"");
      }
    }
    // A '%' that is not a two-hex-digit escape is malformed URL text:
    // URI.create rejects it, so hand-written metas failed later with
    // a generic error. Reject at parse time like fragments; encode a
    // literal '%' as %25. Mirrors the Go commons check.
    for (int i = 0; i < url.length(); i++) {
      if (url.charAt(i) == '%'
          && (i + 2 >= url.length()
              || !isHexDigit(url.charAt(i + 1))
              || !isHexDigit(url.charAt(i + 2)))) {
        throw new IllegalArgumentException(
            "invalid percent-encoding in path template \""
                + url
                + "\": encode a literal '%' as %25");
      }
    }
    if (url.contains("#")) {
      throw new IllegalArgumentException(
          "fragment '#' is not allowed in path template \""
              + url
              + "\": encode a literal '#' as %23");
    }
    checkBraces(url);
    // Limit 2 so a second "?" stays in the query (matches the Go commons
    // SplitN); without it, "a={x}?b={y}" silently lost both query segments.
    String[] parts = url.split("\\?", 2);
    String path = parts[0];
    String query = null;
    if (parts.length == 2) {
      query = parts[1];
    } else if (path.contains("=")) {
      path = null;
      // A query-only template may carry a leading root slash ("/a={x}");
      // strip it so '/' cannot be swallowed into the first segment
      // key/value now that values allow '/'.
      query = parts[0].startsWith("/") ? parts[0].substring(1) : parts[0];
    }

    // An empty segment ("//") in the path portion is invalid: WebpbUtils
    // .isValidPath rejects it, so accepting it here let hand-written metas
    // fail later with a generic error. Reject at parse time like fragments;
    // a "//" in a literal query value (?u=https://a/b) stays legal. Mirrors
    // the Go commons check in plugin/internal/commons.
    if (path != null && path.startsWith("/") && path.contains("//")) {
      throw new IllegalArgumentException(
          "empty segment '//' is not allowed in path template \""
              + url
              + "\": collapse duplicate slashes");
    }

    if (path != null) {
      Matcher pathMatcher = PATH_PATTERN.matcher(path);
      int index = 0;
      while (pathMatcher.find()) {
        UrlSegment segment =
            new UrlSegment(
                path.substring(index, pathMatcher.start()), null, pathMatcher.group(VALUE));
        group.pathSegments.add(segment);
        index = pathMatcher.end();
      }
      group.suffix = path.substring(index);
    }

    if (query != null) {
      java.util.Set<String> seenKeys = new java.util.HashSet<>();
      Matcher queryMatcher = QUERY_PATTERN.matcher(query);
      while (queryMatcher.find()) {
        // Two segments under one key (?w={a}&w={b}) can never bind
        // server-side in WebpbUtils.updateMessage, which reads one
        // parameter list per key. Reject at parse time like fragments.
        String key = queryMatcher.group(KEY);
        if (key != null && !key.isEmpty() && !seenKeys.add(key)) {
          throw new IllegalArgumentException(
              "duplicate query key \"" + key + "\" in path template \"" + url + "\"");
        }
        UrlSegment segment =
            new UrlSegment(null, queryMatcher.group(KEY), queryMatcher.group(VALUE));
        // A key-less literal ending in '=' (?q=) is an empty query
        // value the TS client cannot render; mirror the Go commons
        // rejection so hand-written metas fail here too.
        if ((segment.getKey() == null || segment.getKey().isEmpty())
            && !segment.isAccessor()
            && segment.getValue().endsWith("=")) {
          throw new IllegalArgumentException(
              "invalid query segment \""
                  + segment.getValue()
                  + "\" in path template \""
                  + url
                  + "\": trailing '=' with an empty value, use a flag segment without '=' (for example ?"
                  + segment.getValue().substring(0, segment.getValue().length() - 1)
                  + ")");
        }
        // A placeholder embedded in a larger query value (?q=pre{v}) is
        // not a whole-value accessor: reject it like the Go commons
        // SegmentGroup instead of emitting the literal braces.
        if (!segment.isAccessor()
            && (segment.getValue().contains("{") || segment.getValue().contains("}"))) {
          throw new IllegalArgumentException(
              "placeholder embedded in query value \""
                  + segment.getValue()
                  + "\" of \""
                  + url
                  + "\": use a whole-value placeholder like ?q={field}");
        }
        group.querySegments.add(segment);
      }
    }
    // An accessor query segment looks its value up by query key (or by
    // accessor for keyless segments), while path variables are merged
    // into the same lookup map under their accessor names. A query key
    // equal to a path accessor (?id={q} beside /x/{id}) therefore reads
    // the path value into the query field server-side. Reject it.
    java.util.Set<String> pathAccessors = new java.util.HashSet<>();
    for (UrlSegment segment : group.pathSegments) {
      if (segment.isAccessor()) {
        pathAccessors.add(segment.getValue());
      }
    }
    for (UrlSegment segment : group.querySegments) {
      if (!segment.isAccessor()) {
        continue;
      }
      String lookup =
          segment.getKey() != null && !segment.getKey().isEmpty()
              ? segment.getKey()
              : segment.getValue();
      if (pathAccessors.contains(lookup)) {
        throw new IllegalArgumentException(
            "query key \""
                + lookup
                + "\" collides with path variable \""
                + lookup
                + "\" in path template \""
                + url
                + "\"");
      }
    }
    group.segments.addAll(group.pathSegments);
    group.segments.addAll(group.querySegments);
    return group;
  }

  private static boolean isHexDigit(char c) {
    return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F';
  }

  // Reject isolated { or } that form no valid placeholder, mirroring
  // the Go SegmentGroup checkBraces. Without it "/x/{v" parses with
  // no segments and formatUrl silently emits the literal template.
  private static void checkBraces(String url) {
    String cleaned = PATH_PATTERN.matcher(url).replaceAll("");
    if (cleaned.contains("{") || cleaned.contains("}")) {
      throw new IllegalArgumentException("unbalanced braces in \"" + url + "\"");
    }
  }

  /**
   * If params is empty.
   *
   * @return true if params is empty
   */
  public boolean isEmpty() {
    return pathSegments.isEmpty() && querySegments.isEmpty();
  }

  /**
   * Get path segments.
   *
   * @return list of {@link UrlSegment}
   */
  public List<UrlSegment> getPathSegments() {
    return pathSegments;
  }

  /**
   * Get query segments.
   *
   * @return list of {@link UrlSegment}
   */
  public List<UrlSegment> getQuerySegments() {
    return querySegments;
  }

  /**
   * Get all segments.
   *
   * @return list of segments.
   */
  public List<UrlSegment> getSegments() {
    return segments;
  }

  /**
   * Get suffix of path.
   *
   * @return suffix
   */
  public String getSuffix() {
    return suffix;
  }
}
