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

package io.github.jinganix.webpb.runtime;

import static org.springframework.util.StringUtils.hasLength;

import io.github.jinganix.webpb.commons.SegmentGroup;
import io.github.jinganix.webpb.commons.UrlSegment;
import io.github.jinganix.webpb.runtime.common.JacksonConfig;
import io.github.jinganix.webpb.runtime.common.MessageContext;
import java.lang.reflect.Field;
import java.math.BigDecimal;
import java.math.MathContext;
import java.math.RoundingMode;
import java.net.MalformedURLException;
import java.net.URI;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Collections;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import org.springframework.http.HttpMethod;
import org.springframework.util.CollectionUtils;
import org.springframework.util.StringUtils;
import org.springframework.web.util.UriUtils;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import tools.jackson.databind.node.ObjectNode;

/** Utilities for webpb java runtime. */
public class WebpbUtils {

  private record ContextKey(Class<?> type, String method, String context, String path) {}

  private static final Map<ContextKey, MessageContext> contextCache = new ConcurrentHashMap<>();

  private static final ObjectMapper urlObjectMapper = JacksonConfig.createUrlObjectMapper();

  private static final ObjectMapper transportMapper = JacksonConfig.createTransportObjectMapper();

  private WebpbUtils() {}

  /**
   * Create an {@link ObjectMapper} for formatting.
   *
   * @return {@link ObjectMapper}
   */
  public static ObjectMapper createUrlObjectMapper() {
    return JacksonConfig.createUrlObjectMapper();
  }

  /**
   * Create an {@link ObjectMapper} for transport serialization.
   *
   * @return {@link ObjectMapper}
   */
  public static ObjectMapper createTransportMapper() {
    return JacksonConfig.createTransportObjectMapper();
  }

  /**
   * Read WebpbMeta from a webpb message.
   *
   * @param type Class
   * @return WebpbMeta
   */
  public static WebpbMeta readWebpbMeta(Class<? extends WebpbMessage> type) {
    // Walk the superclass chain: a hand-written subclass of a generated
    // message inherits WEBPB_META (nearest declaration wins, like
    // Java field hiding), and getDeclaredField on the subclass alone
    // missed it and returned null while instance webpbMeta() worked.
    for (Class<?> current = type; current != null; current = current.getSuperclass()) {
      WebpbMeta meta = declaredMeta(current);
      if (meta != null) {
        return meta;
      }
    }
    // Constants can also live on an implemented interface (the mapping
    // processor already resolves WEBPB_PATH/WEBPB_METHOD that way).
    // getDeclaredField never finds interface fields, so without this
    // pass readWebpbMeta returned null for a message whose webpbMeta()
    // reads an interface constant.
    Set<Class<?>> visited = new HashSet<>();
    for (Class<?> current = type; current != null; current = current.getSuperclass()) {
      for (Class<?> iface : current.getInterfaces()) {
        WebpbMeta meta = metaFromInterface(iface, visited);
        if (meta != null) {
          return meta;
        }
      }
    }
    return null;
  }

  private static WebpbMeta metaFromInterface(Class<?> type, Set<Class<?>> visited) {
    if (type == null || !visited.add(type)) {
      return null;
    }
    WebpbMeta meta = declaredMeta(type);
    if (meta != null) {
      return meta;
    }
    for (Class<?> parent : type.getInterfaces()) {
      meta = metaFromInterface(parent, visited);
      if (meta != null) {
        return meta;
      }
    }
    return null;
  }

  private static WebpbMeta declaredMeta(Class<?> type) {
    try {
      Field field = type.getDeclaredField("WEBPB_META");
      // A hand-written message may inherit the constant from a
      // package-private interface; its public field is still
      // inaccessible to this class without setAccessible.
      if (!field.canAccess(null)) {
        field.setAccessible(true);
      }
      return (WebpbMeta) field.get(null);
    } catch (NoSuchFieldException | IllegalAccessException | RuntimeException e) {
      return null;
    }
  }

  /**
   * Format request url from API base url and {@link WebpbMeta}.
   *
   * @param message {@link WebpbMessage}
   * @return formatted url
   */
  public static String formatUrl(WebpbMessage message) {
    return formatUrl(urlObjectMapper, message);
  }

  /**
   * Format request url from API base url and {@link WebpbMeta}.
   *
   * @param objectMapper objectMapper to extract message properties
   * @param message {@link WebpbMessage}
   * @return formatted url
   */
  public static String formatUrl(ObjectMapper objectMapper, WebpbMessage message) {
    MessageContext context = getContext(message);
    String path = context.getPath();
    if (!context.getSegmentGroup().isEmpty()) {
      JsonNode data = objectMapper.convertValue(message, JsonNode.class);
      path = formatPath(data, context.getSegmentGroup(), null);
    }
    if (!path.startsWith("/")) {
      return path;
    }
    return joinPath(context.getContext(), path);
  }

  /**
   * Format request url from API base url and {@link WebpbMeta}.
   *
   * @param baseUrl {@link URL}
   * @param objectMapper objectMapper to extract message properties
   * @param message {@link WebpbMessage}
   * @return formatted url
   */
  public static String formatUrl(URL baseUrl, ObjectMapper objectMapper, WebpbMessage message) {
    if (baseUrl == null) {
      return formatUrl(objectMapper, message);
    }
    MessageContext context = getContext(message);
    if (!context.getPath().startsWith("/")) {
      throw new RuntimeException(
          String.format("Can not concat baseUrl: %s with path: %s", baseUrl, context.getPath()));
    }
    String path = context.getPath();
    if (!context.getSegmentGroup().isEmpty()) {
      JsonNode data = objectMapper.convertValue(message, JsonNode.class);
      path = formatPath(data, context.getSegmentGroup(), baseUrl.getQuery());
    }
    String file = joinPath(baseUrl.getPath(), context.getContext(), path);
    // Keep the base query when no segment formatting added one. The root
    // case (file == "/") returns baseUrl.toString() in concatUrl, which
    // already carries the query; a base path ("/api") would lose it here.
    if (!"/".equals(file) && !file.contains("?") && StringUtils.hasLength(baseUrl.getQuery())) {
      file += "?" + baseUrl.getQuery();
    }
    return concatUrl(baseUrl, file);
  }

  private static String concatUrl(URL baseUrl, String file) {
    if ("/".equals(file)) {
      return baseUrl.toString();
    }
    // Same output as the deprecated new URL(protocol, host, port, file) without the warning.
    StringBuilder builder = new StringBuilder();
    builder.append(baseUrl.getProtocol()).append("://").append(baseUrl.getHost());
    if (baseUrl.getPort() != -1) {
      builder.append(':').append(baseUrl.getPort());
    }
    return builder.append(file).toString();
  }

  /**
   * Test if a path is valid for webpb.
   *
   * @param path path to test
   * @return true if valid
   */
  public static boolean isValidPath(String path) {
    if (path == null) {
      return false;
    }
    if (!hasLength(path) || "/".equals(path)) {
      return true;
    }
    // Only the path portion before '?' can contain an empty segment;
    // a "//" in a literal query value (e.g. ?u=https://a/b) is valid
    // and the TS/Go formatters accept it.
    String pathPortion = path.split("\\?", 2)[0];
    if (path.startsWith("/") && pathPortion.contains("//")) {
      return false;
    }
    try {
      String url = path.startsWith("/") ? "https://a" + path : path;
      // Encode spaces and other URI-illegal literal characters like the
      // downstream encodePathSegment does; URL accepted them, URI rejects.
      // Generators accept these characters in literal segments (the TS
      // client percent-encodes them via fetch), so validation must too.
      URI.create(encodeUriIllegalChars(url)).toURL();
    } catch (MalformedURLException | IllegalArgumentException e) {
      return false;
    }
    return true;
  }

  // A context is a literal path prefix: '?' or '#' would corrupt the
  // joined URL structure, braces are not valid URI characters in a
  // literal segment, and an empty segment ("//") in the normalized
  // prefix matches no route. Mirrors the generators' ValidateContext.
  private static boolean isValidContext(String context) {
    if (context == null || context.isEmpty()) {
      return true;
    }
    if (context.contains("#")
        || context.contains("?")
        || context.contains("{")
        || context.contains("}")) {
      return false;
    }
    String normalized = context.replaceFirst("^/+", "");
    if (normalized.contains("//")) {
      return false;
    }
    for (int i = 0; i < context.length(); i++) {
      char c = context.charAt(i);
      if (c < 0x20 || c == 0x7f) {
        return false;
      }
      // A '%' that is not a two-hex-digit escape makes URI.create
      // reject the joined URL; the generators reject it at parse
      // time, so mirror that here for hand-written metas.
      if (c == '%'
          && (i + 2 >= context.length()
              || !isHexDigit(context.charAt(i + 1))
              || !isHexDigit(context.charAt(i + 2)))) {
        return false;
      }
    }
    return true;
  }

  private static boolean isHexDigit(char c) {
    return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F';
  }

  /** Clear context cache. */
  public static void clearContextCache() {
    contextCache.clear();
  }

  /**
   * Get or create context for {@link WebpbMessage}.
   *
   * @param message {@link WebpbMessage}
   * @return {@link MessageContext}
   */
  public static MessageContext getContext(WebpbMessage message) {
    WebpbMeta meta = message.webpbMeta();
    ContextKey key;
    if (meta == null) {
      key = new ContextKey(message.getClass(), null, null, null);
    } else {
      String method = meta.getMethod();
      key =
          new ContextKey(
              message.getClass(),
              method == null ? null : method.toUpperCase(Locale.ROOT),
              meta.getContext(),
              meta.getPath());
    }
    MessageContext context =
        contextCache.computeIfAbsent(
            key,
            k -> {
              if (meta == null) {
                return MessageContext.NULL_CONTEXT;
              }
              if (!hasLength(meta.getMethod())) {
                return MessageContext.NULL_CONTEXT;
              }
              if (!isValidPath(meta.getPath())) {
                return MessageContext.NULL_CONTEXT;
              }
              if (!isValidContext(meta.getContext())) {
                return MessageContext.NULL_CONTEXT;
              }
              return new MessageContext()
                  .setMethod(HttpMethod.valueOf(meta.getMethod().toUpperCase(Locale.ROOT)))
                  .setContext(meta.getContext())
                  .setPath(meta.getPath())
                  .setSegmentGroup(SegmentGroup.of(meta.getPath()));
            });
    if (context == MessageContext.NULL_CONTEXT) {
      throw new RuntimeException("Invalid meta method, path, or context.");
    }
    return context;
  }

  private static String formatPath(JsonNode data, SegmentGroup group, String query) {
    StringBuilder builder = new StringBuilder();
    for (UrlSegment segment : group.getPathSegments()) {
      builder.append(segment.getPrefix());
      String value = resolvePathValue(resolveNode(data, segment.getValue()));
      if (!hasLength(value)) {
        throw new RuntimeException(
            String.format("Path variable '%s' not found", segment.getValue()));
      }
      // Match Go PathValue / TS encodeURIComponent: Spring's
      // encodePathSegment leaves sub-delims and pchar extras such as
      // ',' ';' '@' ':' '$' '&' '=' '+' untouched, but the other
      // runtimes percent-encode them inside a path segment.
      builder.append(encodePathValue(value));
    }
    builder.append(group.getSuffix());
    String link = "?";
    if (StringUtils.hasLength(query)) {
      builder.append("?").append(query);
      link = "&";
    }
    for (UrlSegment segment : group.getQuerySegments()) {
      if (segment.isAccessor()) {
        JsonNode node = resolveNode(data, segment.getValue());
        if (node != null && node.isObject() && hasLength(segment.getKey())) {
          // Map query field: expand entries into repeated key=k,v parameters,
          // matching TS query() and Go Query(). Empty inner values emit the
          // key only; empty map keys are skipped.
          List<String> mapKeys = new ArrayList<>();
          node.propertyNames().forEach(mapKeys::add);
          Collections.sort(mapKeys);
          for (String mapKey : mapKeys) {
            if (!hasLength(mapKey)) {
              continue;
            }
            JsonNode mapValue = node.get(mapKey);
            String value = stringifyNode(mapValue);
            if (mapValue == null
                || mapValue.isNull()
                || (mapValue.isString() && !hasLength(value))) {
              appendQuery(builder, link, segment.getKey(), mapKey);
            } else {
              appendQuery(builder, link, segment.getKey(), mapKey + "," + value);
            }
            link = "&";
          }
        } else if (node != null && node.isArray()) {
          // Repeated query field: emit one key=value per element, matching
          // the server-side collection handling in updateMessage (which
          // reads repeated parameter values). resolve() on an array node
          // yields "", which used to drop the parameter silently.
          for (JsonNode element : node) {
            String value = stringifyNode(element);
            if (hasLength(value) && !"null".equals(value)) {
              appendQuery(builder, link, segment.getKey(), value);
              link = "&";
            }
          }
        } else if (node != null && node.isObject()) {
          // Flag-only query segment (empty key) has no k=v form for a map:
          // skip it like TS query() and Go Query().
        } else if (node != null) {
          String value = stringifyNode(node);
          if (hasLength(value) && !"null".equals(value)) {
            appendQuery(builder, link, segment.getKey(), value);
            link = "&";
          }
        }
      } else if (StringUtils.hasLength(segment.getKey())) {
        builder.append(link).append(segment.getKey()).append("=").append(segment.getValue());
        link = "&";
      } else {
        builder.append(link).append(segment.getValue());
        link = "&";
      }
    }
    return builder.toString();
  }

  // Percent-encodes like TS encodeURIComponent / Go urlEncode, which
  // the Spring encoders only approximate: encodePathSegment leaves
  // sub-delims raw, and encodeQueryParam additionally leaves '/', '?',
  // '+' and ',' raw (a raw '+' reads back as a space in query form
  // decoding, and a raw '?' would start a second query string).
  // Unpaired surrogates (reachable through JSON "\ud800" escapes)
  // have no UTF-8 encoding: Spring's encoder substitutes '?', while
  // the TS runtime sanitizes them to U+FFFD before percent-encoding
  // and Go's JSON decoder does the same. Sanitize first so all three
  // clients send %EF%BF%BD for the same value.
  private static String sanitizeLoneSurrogates(String value) {
    StringBuilder out = null;
    for (int i = 0; i < value.length(); i++) {
      char c = value.charAt(i);
      boolean loneHigh =
          Character.isHighSurrogate(c)
              && (i + 1 >= value.length() || !Character.isLowSurrogate(value.charAt(i + 1)));
      boolean loneLow =
          Character.isLowSurrogate(c)
              && (i == 0 || !Character.isHighSurrogate(value.charAt(i - 1)));
      if (loneHigh || loneLow) {
        if (out == null) {
          out = new StringBuilder(value.length());
          out.append(value, 0, i);
        }
        out.append('\uFFFD');
      } else if (out != null) {
        out.append(c);
      }
    }
    return out == null ? value : out.toString();
  }

  private static String encodePathValue(String value) {
    return UriUtils.encodePathSegment(sanitizeLoneSurrogates(value), StandardCharsets.UTF_8)
        .replace(",", "%2C")
        .replace(";", "%3B")
        .replace("@", "%40")
        .replace(":", "%3A")
        .replace("$", "%24")
        .replace("&", "%26")
        .replace("=", "%3D")
        .replace("+", "%2B");
  }

  private static String encodeQueryValue(String value) {
    return UriUtils.encodeQueryParam(sanitizeLoneSurrogates(value), StandardCharsets.UTF_8)
        .replace("/", "%2F")
        .replace("?", "%3F")
        .replace("+", "%2B")
        .replace(",", "%2C")
        .replace(";", "%3B")
        .replace("@", "%40")
        .replace(":", "%3A")
        .replace("$", "%24");
  }

  private static void appendQuery(StringBuilder builder, String link, String key, String value) {
    builder.append(link);
    if (StringUtils.hasLength(key)) {
      builder.append(key).append("=");
    }
    builder.append(encodeQueryValue(value));
  }

  private static JsonNode resolveNode(JsonNode jsonNode, String accessor) {
    for (String part : accessor.split("\\.")) {
      if (jsonNode == null) {
        return null;
      }
      jsonNode = jsonNode.get(part);
      if (jsonNode == null) {
        return null;
      }
    }
    return jsonNode;
  }

  // Repeated path fields join with commas, matching Go PathValue and TS
  // String(array); asString() on an array node throws instead.
  private static String resolvePathValue(JsonNode node) {
    if (node == null) {
      return null;
    }
    if (node.isArray()) {
      List<String> parts = new ArrayList<>();
      for (JsonNode element : node) {
        String part = stringifyNode(element);
        parts.add("null".equals(part) ? "" : part);
      }
      return String.join(",", parts);
    }
    return stringifyNode(node);
  }

  // Floating point nodes render the way TS String(number) and the Go
  // runtime's formatFloatJs do: shortest round-trip digits, plain
  // notation for exponents in (-6, 21], and "0" for both zeroes.
  // JsonNode.asString() delegates to Double/Float.toString, which
  // switches to scientific notation ("1.5E7", "1.0E-5") outside a much
  // narrower range and keeps the sign of -0.0, diverging from the
  // other runtimes for ordinary magnitudes.
  private static String stringifyNode(JsonNode node) {
    if (node.isArray()) {
      // Nested arrays join flat, like TS String(array): a repeated
      // element that is itself an array ([]byte rows) used to render
      // as "" via asString() and drop out of the join entirely.
      List<String> parts = new ArrayList<>();
      for (JsonNode element : node) {
        String part = stringifyNode(element);
        parts.add("null".equals(part) ? "" : part);
      }
      return String.join(",", parts);
    }
    if (node.isFloatingPointNumber()) {
      if (node.isFloat()) {
        float value = node.floatValue();
        return formatFloatJs(value, shortestDecimal(value, Float.toString(value), true));
      }
      double value = node.doubleValue();
      return formatFloatJs(value, shortestDecimal(value, Double.toString(value), false));
    }
    return node.asString();
  }

  // Double/Float.toString is not always the shortest digit string that
  // JS String(number) and Go FormatFloat choose: for the tiniest
  // subnormals it emits two digits where one digit already round-trips
  // and is closer (Double.MIN_VALUE -> "4.9E-324" here vs "5e-324" in
  // JS/Go; Float.MIN_VALUE -> "1.4E-45" vs Go float32 "1e-45"). Try
  // fewer significant digits, correctly rounded from the exact binary
  // value, and keep the first length that parses back to the value.
  private static String shortestDecimal(double value, String javaShortest, boolean isFloat) {
    if (!Double.isFinite(value) || value == 0) {
      return javaShortest;
    }
    double abs = Math.abs(value);
    int digits =
        new BigDecimal(javaShortest).abs().stripTrailingZeros().unscaledValue().toString().length();
    if (digits <= 1) {
      return javaShortest;
    }
    BigDecimal exact = new BigDecimal(abs);
    for (int precision = 1; precision < digits; precision++) {
      BigDecimal candidate =
          exact.round(new MathContext(precision, RoundingMode.HALF_EVEN)).stripTrailingZeros();
      boolean roundTrips =
          isFloat
              ? Float.parseFloat(candidate.toString()) == (float) abs
              : Double.parseDouble(candidate.toString()) == abs;
      if (roundTrips) {
        return candidate.toString();
      }
    }
    return javaShortest;
  }

  private static String formatFloatJs(double value, String shortest) {
    if (Double.isNaN(value)) {
      return "NaN";
    }
    if (Double.isInfinite(value)) {
      return value > 0 ? "Infinity" : "-Infinity";
    }
    if (value == 0) {
      return "0";
    }
    boolean negative = value < 0;
    BigDecimal decimal = new BigDecimal(shortest).abs().stripTrailingZeros();
    String digits = decimal.unscaledValue().toString();
    int k = digits.length();
    int n = k - decimal.scale();
    StringBuilder out = new StringBuilder();
    if (negative) {
      out.append('-');
    }
    if (k <= n && n <= 21) {
      out.append(digits).append("0".repeat(n - k));
    } else if (0 < n && n <= 21) {
      out.append(digits, 0, n).append('.').append(digits.substring(n));
    } else if (-6 < n && n <= 0) {
      out.append("0.").append("0".repeat(-n)).append(digits);
    } else {
      int exponent = n - 1;
      out.append(digits.charAt(0));
      if (k > 1) {
        out.append('.').append(digits.substring(1));
      }
      out.append('e');
      if (exponent >= 0) {
        out.append('+');
      }
      out.append(exponent);
    }
    return out.toString();
  }

  /**
   * Update a message extends from {@link WebpbMessage}.
   *
   * @param message message extends from {@link WebpbMessage}
   * @param variablesMap map of variables
   * @param <T> type extends from {@link WebpbMessage}
   * @return T
   */
  public static <T extends WebpbMessage> T updateMessage(
      T message, Map<String, List<String>> variablesMap) {
    if (CollectionUtils.isEmpty(variablesMap)) {
      return message;
    }

    WebpbMeta meta = message.webpbMeta();
    if (meta == null) {
      return message;
    }
    SegmentGroup group = SegmentGroup.of(meta.getPath());
    ObjectNode objectNode = urlObjectMapper.createObjectNode();
    for (UrlSegment segment : group.getSegments()) {
      if (!segment.isAccessor()) {
        continue;
      }
      String key = segment.getKey();
      String accessor = segment.getValue();
      List<String> values = variablesMap.get(StringUtils.hasLength(key) ? key : accessor);
      if (values == null || values.isEmpty()) {
        continue;
      }
      String[] accessors = accessor.split("\\.");
      ObjectNode targetNode = findNode(objectNode, accessors);
      String fieldName = accessors[accessors.length - 1];
      boolean collection = isCollectionField(message.getClass(), accessors);
      if (collection) {
        var arrayNode = urlObjectMapper.createArrayNode();
        for (String value : values) {
          if (value != null) {
            arrayNode.add(value);
          }
        }
        targetNode.set(fieldName, arrayNode);
      } else {
        if (values.size() > 1) {
          throw new IllegalArgumentException(
              "Duplicate query parameter '"
                  + (StringUtils.hasLength(key) ? key : accessor)
                  + "' for single-value field '"
                  + accessor
                  + "'");
        }
        String value = values.get(0);
        if (value != null) {
          targetNode.put(fieldName, value);
        }
      }
    }
    try {
      return urlObjectMapper.readerForUpdating(message).readValue(objectNode);
    } catch (Exception e) {
      throw new RuntimeException(e);
    }
  }

  private static boolean isCollectionField(Class<?> messageClass, String[] accessors) {
    Class<?> current = messageClass;
    for (int i = 0; i < accessors.length; i++) {
      Field field = findField(current, accessors[i]);
      if (field == null) {
        return false;
      }
      if (i == accessors.length - 1) {
        Class<?> type = field.getType();
        return Collection.class.isAssignableFrom(type) || type.isArray();
      }
      current = field.getType();
      if (current == null) {
        return false;
      }
    }
    return false;
  }

  private static Field findField(Class<?> clazz, String name) {
    Class<?> current = clazz;
    while (current != null && current != Object.class) {
      try {
        Field field = current.getDeclaredField(name);
        field.setAccessible(true);
        return field;
      } catch (NoSuchFieldException e) {
        current = current.getSuperclass();
      }
    }
    return null;
  }

  /**
   * Serialize a {@link WebpbMessage} to string.
   *
   * @param message {@link WebpbMessage}
   * @return value
   */
  public static String serialize(WebpbMessage message) {
    return transportMapper.writeValueAsString(message);
  }

  /**
   * Deserialize a {@link WebpbMessage} from string value.
   *
   * @param value string value
   * @param type message type
   * @param <T> type
   * @return message
   */
  public static <T extends WebpbMessage> T deserialize(String value, Class<T> type) {
    return transportMapper.readValue(value, type);
  }

  private static ObjectNode findNode(ObjectNode objectNode, String[] accessors) {
    for (int i = 0; i < accessors.length - 1; i++) {
      String accessor = accessors[i];
      ObjectNode subNode = (ObjectNode) objectNode.get(accessor);
      if (subNode == null) {
        subNode = urlObjectMapper.createObjectNode();
        objectNode.set(accessor, subNode);
      }
      objectNode = subNode;
    }
    return objectNode;
  }

  private static String joinPath(String... segments) {
    if (segments == null || segments.length == 0) {
      return "/";
    }
    StringBuilder builder = new StringBuilder();
    for (String segment : segments) {
      segment = (segment == null) ? "" : segment;
      trimSlash(builder);
      if (segment.startsWith("/")) {
        builder.append(segment);
      } else {
        builder.append("/").append(segment);
      }
    }
    // Keep a lone root slash: trimming it would turn the root path
    // "/" with an empty context into an empty URL. The trim applies
    // only to the path portion: a trailing '/' after '?' is literal
    // query data (?next=/home/), not a path separator.
    if (builder.length() > 1
        && builder.charAt(builder.length() - 1) == '/'
        && builder.indexOf("?") < 0) {
      builder.deleteCharAt(builder.length() - 1);
    }
    // Literal spaces (and other URI-illegal characters such as '|',
    // '^' or '\\') from the template are accepted by isValidPath and
    // by the TS client (fetch percent-encodes them), but URI.create
    // rejects them raw; encode before parsing so formatUrl does not
    // throw IllegalArgumentException on an otherwise valid path.
    return URI.create(encodeUriIllegalChars(builder.toString())).normalize().toString();
  }

  // Percent-encodes characters URI.create rejects raw but the other
  // runtimes accept in literal path/query text (fetch encodes them in
  // the URL parser). '%' is left alone so already-encoded values from
  // formatPath pass through unchanged.
  private static String encodeUriIllegalChars(String value) {
    return value
        .replace(" ", "%20")
        .replace("\\", "%5C")
        .replace("|", "%7C")
        .replace("<", "%3C")
        .replace(">", "%3E")
        .replace("\"", "%22")
        .replace("^", "%5E")
        .replace("`", "%60")
        .replace("{", "%7B")
        .replace("}", "%7D")
        .replace("[", "%5B")
        .replace("]", "%5D");
  }

  private static void trimSlash(StringBuilder builder) {
    if (builder.length() > 0 && builder.charAt(builder.length() - 1) == '/') {
      builder.deleteCharAt(builder.length() - 1);
    }
  }
}
