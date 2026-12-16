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

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import io.github.jinganix.webpb.runtime.model.BadRequest;
import io.github.jinganix.webpb.runtime.model.EncodingRequest;
import io.github.jinganix.webpb.runtime.model.FooRequest;
import io.github.jinganix.webpb.runtime.model.InheritedMetaRequest;
import io.github.jinganix.webpb.runtime.model.LiteralQueryRequest;
import io.github.jinganix.webpb.runtime.model.Pageable;
import java.net.MalformedURLException;
import java.net.URI;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.ObjectMapper;

@DisplayName("WebpbUtils")
class WebpbUtilsTest {

  private final ObjectMapper objectMapper = new ObjectMapper();

  @Test
  @DisplayName("should return webpb meta when message defines it")
  void shouldReturnWebpbMetaWhenMessageDefinesIt() {
    // When / Then
    assertThat(WebpbUtils.readWebpbMeta(FooRequest.class)).isNotNull();
  }

  @Test
  @DisplayName("should return inherited webpb meta for a subclass")
  void shouldReturnInheritedWebpbMetaForSubclass() {
    // When / Then: a hand-written subclass of a generated message
    // inherits WEBPB_META (and webpbMeta()); getDeclaredField on the
    // subclass alone missed it and returned null.
    assertThat(WebpbUtils.readWebpbMeta(InheritedMetaRequest.class))
        .isSameAs(WebpbUtils.readWebpbMeta(FooRequest.class));
  }

  @Test
  @DisplayName("should return null when message has no webpb meta")
  void shouldReturnNullWhenMessageHasNoWebpbMeta() {
    // When / Then
    assertThat(WebpbUtils.readWebpbMeta(BadRequest.class)).isNull();
  }

  @Test
  @DisplayName("should validate paths when given various inputs")
  void shouldValidatePathsWhenGivenVariousInputs() {
    // When / Then
    assertThat(WebpbUtils.isValidPath(null)).isFalse();
    assertThat(WebpbUtils.isValidPath("//")).isFalse();
    assertThat(WebpbUtils.isValidPath("abc")).isFalse();
    assertThat(WebpbUtils.isValidPath("")).isTrue();
    assertThat(WebpbUtils.isValidPath("/ /")).isTrue();
    assertThat(WebpbUtils.isValidPath("/")).isTrue();
    assertThat(WebpbUtils.isValidPath("/abc")).isTrue();
    assertThat(WebpbUtils.isValidPath("https://abc")).isTrue();
    assertThat(WebpbUtils.isValidPath("https://a/{b}")).isTrue();
    // A "//" inside a literal query value (e.g. a URL template) is not
    // an empty path segment; only the path portion before '?' matters.
    assertThat(WebpbUtils.isValidPath("/cb?u=https://a/b")).isTrue();
    assertThat(WebpbUtils.isValidPath("/a//b?u=https://a/b")).isFalse();
  }

  @Test
  @DisplayName("should format url with a literal query URL value")
  void shouldFormatUrlWithLiteralQueryUrlValue() {
    // When / Then
    assertThat(WebpbUtils.formatUrl(objectMapper, new LiteralQueryRequest()))
        .isEqualTo("/cb?u=https://a/b");
  }

  @Test
  @DisplayName("should format url when base url is provided")
  void shouldFormatUrlWhenBaseUrlIsProvided() throws MalformedURLException {
    // Given

    // When
    String url =
        WebpbUtils.formatUrl(URI.create("https://abc").toURL(), objectMapper, new FooRequest());

    // Then
    assertThat(url).isEqualTo("https://abc/domain/123/action?p=true&size=20&page=10");
  }

  @Test
  @DisplayName("should percent-encode path and query values like TS and Go")
  void shouldEncodePathAndQueryValuesLikeTsAndGo() {
    // When: Spring's encoders leave sub-delims (';', '@', ':', '$',
    // '&', '=', '+') and query '/', '?', '+' raw, while TS
    // encodeURIComponent and Go urlEncode percent-encode them all.
    String url =
        WebpbUtils.formatUrl(
            null,
            objectMapper,
            new EncodingRequest().setId("a;b@c:d$e&f=g+h,i").setQ("a/b?c+d,e;$"));

    // Then
    assertThat(url).isEqualTo("/x/a%3Bb%40c%3Ad%24e%26f%3Dg%2Bh%2Ci?q=a%2Fb%3Fc%2Bd%2Ce%3B%24");
  }

  @Test
  @DisplayName("should format url when pageable fields are null")
  void shouldFormatUrlWhenPageableFieldsAreNull() throws MalformedURLException {
    // Given

    // When
    String url =
        WebpbUtils.formatUrl(
            URI.create("https://abc").toURL(),
            objectMapper,
            new FooRequest().setPageable(new Pageable().setPage(null).setSize(null)));

    // Then
    assertThat(url).isEqualTo("https://abc/domain/123/action?p=true");
  }

  @Test
  @DisplayName("should format url when no base url is provided")
  void shouldFormatUrlWhenNoBaseUrlIsProvided() {
    // Given

    // When
    String url = WebpbUtils.formatUrl(null, objectMapper, new FooRequest());

    // Then
    assertThat(url).isEqualTo("/domain/123/action?p=true&size=20&page=10");
  }

  @Test
  @DisplayName("should format url when base url already has query parameters")
  void shouldFormatUrlWhenBaseUrlAlreadyHasQueryParameters() throws MalformedURLException {
    // Given

    // When
    String url =
        WebpbUtils.formatUrl(URI.create("https://a?a=1").toURL(), objectMapper, new FooRequest());

    // Then
    assertThat(url).isEqualTo("https://a/domain/123/action?a=1&p=true&size=20&page=10");
  }

  @Test
  @DisplayName("should keep base url query when path has no variables")
  void shouldKeepBaseUrlQueryWhenPathHasNoVariables() throws MalformedURLException {
    // Given
    FooRequest request =
        new FooRequest(WebpbMeta.builder().method("GET").path("/domain/action").build());

    // When
    String url =
        WebpbUtils.formatUrl(URI.create("https://a?token=abc").toURL(), objectMapper, request);

    // Then
    assertThat(url).isEqualTo("https://a/domain/action?token=abc");
  }

  @Test
  @DisplayName("should keep base url query when path already has a query")
  void shouldKeepBaseUrlQueryWhenPathAlreadyHasAQuery() throws MalformedURLException {
    // Given
    FooRequest request =
        new FooRequest(WebpbMeta.builder().method("GET").path("/domain?p=true").build());

    // When
    String url =
        WebpbUtils.formatUrl(URI.create("https://a?token=abc").toURL(), objectMapper, request);

    // Then
    assertThat(url).isEqualTo("https://a/domain?token=abc&p=true");
  }

  @Test
  @DisplayName("should format url when path contains only query parameters")
  void shouldFormatUrlWhenPathContainsOnlyQueryParameters() {
    // Given

    // When
    String url =
        WebpbUtils.formatUrl(
            null,
            objectMapper,
            new FooRequest(
                WebpbMeta.builder()
                    .method("GET")
                    .path("/pagination={pagination}&size={pageable.size}&page={pageable.page}")
                    .build()));

    // Then
    assertThat(url).isEqualTo("?pagination=true&size=20&page=10");
  }

  @Test
  @DisplayName("should keep base url query for root path when base has a path")
  void shouldKeepBaseUrlQueryForRootPathWhenBaseHasPath() throws MalformedURLException {
    // Given
    FooRequest request = new FooRequest(WebpbMeta.builder().method("GET").path("/").build());

    // When
    String url =
        WebpbUtils.formatUrl(URI.create("https://a/api?token=abc").toURL(), objectMapper, request);

    // Then
    assertThat(url).isEqualTo("https://a/api?token=abc");
  }

  @Test
  @DisplayName("should format url when path is root and base url is provided")
  void shouldFormatUrlWhenPathIsRootAndBaseUrlIsProvided() throws MalformedURLException {
    // Given

    // When
    String url =
        WebpbUtils.formatUrl(
            URI.create("https://domain").toURL(),
            objectMapper,
            new FooRequest(WebpbMeta.builder().method("GET").path("/").build()));

    // Then
    assertThat(url).isEqualTo("https://domain");
  }

  @Test
  @DisplayName("should format url when context is set and base url is provided")
  void shouldFormatUrlWhenContextIsSetAndBaseUrlIsProvided() throws MalformedURLException {
    // Given

    // When
    String url =
        WebpbUtils.formatUrl(
            URI.create("https://domain").toURL(),
            objectMapper,
            new FooRequest(WebpbMeta.builder().method("GET").context("ctx").path("/").build()));

    // Then
    assertThat(url).isEqualTo("https://domain/ctx");
  }

  @Test
  @DisplayName("should format url when context is set and no base url is provided")
  void shouldFormatUrlWhenContextIsSetAndNoBaseUrlIsProvided() {
    // Given

    // When
    String url =
        WebpbUtils.formatUrl(
            new FooRequest(WebpbMeta.builder().method("GET").context("ctx").path("/a/b").build()));

    // Then
    assertThat(url).isEqualTo("/ctx/a/b");
  }

  @Test
  @DisplayName("should format url when path is absolute and no base url is provided")
  void shouldFormatUrlWhenPathIsAbsoluteAndNoBaseUrlIsProvided() {
    // Given

    // When
    String url =
        WebpbUtils.formatUrl(
            new FooRequest(
                WebpbMeta.builder().method("GET").context("ctx").path("https://a.com/b").build()));

    // Then
    assertThat(url).isEqualTo("https://a.com/b");
  }

  @Test
  @DisplayName("should format absolute path when no base url is provided")
  void shouldFormatAbsolutePathWhenNoBaseUrlIsProvided() {
    // Given

    // When
    String url =
        WebpbUtils.formatUrl(
            null,
            objectMapper,
            new FooRequest(WebpbMeta.builder().method("GET").path("https://domain").build()));

    // Then
    assertThat(url).isEqualTo("https://domain");
  }

  @Test
  @DisplayName("should throw when path is absolute url and base url is provided")
  void shouldThrowWhenPathIsAbsoluteUrlAndBaseUrlIsProvided() {
    // Given
    FooRequest request =
        new FooRequest(WebpbMeta.builder().method("GET").path("https://domain").build());

    // When / Then
    assertThatThrownBy(
            () -> WebpbUtils.formatUrl(URI.create("https://abc").toURL(), objectMapper, request))
        .isInstanceOf(RuntimeException.class);
  }

  @Test
  @DisplayName("should omit missing query values when request field is absent")
  void shouldOmitMissingQueryValuesWhenRequestFieldIsAbsent() {
    // Given

    // When
    String url =
        WebpbUtils.formatUrl(
            null,
            objectMapper,
            new FooRequest(WebpbMeta.builder().method("GET").path("https://domain?a={a}").build()));

    // Then
    assertThat(url).isEqualTo("https://domain");
  }

  @Test
  @DisplayName("should reject a query placeholder with trailing text like the Go SegmentGroup")
  void shouldRejectQueryPlaceholderWithTrailingText() {
    // A placeholder embedded in a larger query value is not a whole-value
    // accessor: codegen rejects it (Go commons), so the runtime must not
    // silently emit the literal braces either.
    assertThatThrownBy(() ->
            WebpbUtils.formatUrl(
                null,
                objectMapper,
                new FooRequest(
                    WebpbMeta.builder()
                        .method("GET")
                        .path("https://domain?data={data}hello")
                        .build())))
        .isInstanceOf(IllegalArgumentException.class);
  }

  @Test
  @DisplayName("should preserve static query suffix when no placeholders are present")
  void shouldPreserveStaticQuerySuffixWhenNoPlaceholdersArePresent() {
    // Given

    // When
    String url =
        WebpbUtils.formatUrl(
            null,
            objectMapper,
            new FooRequest(WebpbMeta.builder().method("GET").path("https://domain?hello").build()));

    // Then
    assertThat(url).isEqualTo("https://domain?hello");
  }

  @Test
  @DisplayName("should substitute multiple path variables when all values exist")
  void shouldSubstituteMultiplePathVariablesWhenAllValuesExist() {
    // Given

    // When
    String url =
        WebpbUtils.formatUrl(
            null,
            objectMapper,
            new FooRequest(
                WebpbMeta.builder()
                    .method("GET")
                    .path("https://{pagination}/{pageable.page}/{pageable.size}")
                    .build()));

    // Then
    assertThat(url).isEqualTo("https://true/10/20");
  }

  @Test
  @DisplayName("should throw when path variable is not found on message")
  void shouldThrowWhenPathVariableIsNotFoundOnMessage() {
    // Given

    // When / Then
    assertThatThrownBy(() ->
            WebpbUtils.formatUrl(
                null,
                objectMapper,
                new FooRequest(WebpbMeta.builder().method("GET").path("https://a/{b}/c").build())))
        .isInstanceOf(RuntimeException.class);
  }

  @Test
  @DisplayName("should update message fields when parameters are provided")
  void shouldUpdateMessageFieldsWhenParametersAreProvided() {
    // Given
    Map<String, List<String>> map = new HashMap<>();
    map.put("id", List.of("12345678"));
    map.put("size", List.of("111"));
    map.put("page", List.of("222"));
    map.put("fake1", null);

    // When
    FooRequest message = WebpbUtils.updateMessage(new FooRequest(), map);

    // Then
    assertThat(message.getId()).isEqualTo(12345678);
    assertThat(message.getPageable().getSize()).isEqualTo(111);
  }

  @Test
  @DisplayName("should build array node when collection field has duplicate keys")
  void shouldBuildArrayNodeWhenCollectionFieldHasDuplicateKeys() {
    // Given
    Map<String, List<String>> map = Map.of("tag", List.of("a", "b", "c"));

    // When
    io.github.jinganix.webpb.runtime.model.CollectionRequest message =
        WebpbUtils.updateMessage(
            new io.github.jinganix.webpb.runtime.model.CollectionRequest(), map);

    // Then
    assertThat(message.getTags()).containsExactly("a", "b", "c");
  }

  @Test
  @DisplayName("should percent-encode literal spaces in template path")
  void shouldPercentEncodeLiteralSpaces() {
    // Given a template with a literal space segment: isValidPath
    // accepts it and the TS client encode it via fetch, so formatUrl
    // must encode it instead of throwing from URI.create.
    io.github.jinganix.webpb.runtime.model.EncodingRequest message =
        new io.github.jinganix.webpb.runtime.model.EncodingRequest();
    message.setWebpbMeta(WebpbMeta.builder().method("GET").path("/a b/{id}").build());
    message.setId("1");

    // When
    String url = WebpbUtils.formatUrl(objectMapper, message);

    // Then
    assertThat(url).isEqualTo("/a%20b/1");
  }

  @Test
  @DisplayName("should encode lone surrogates as replacement char like TS/Go")
  void shouldEncodeLoneSurrogatesAsReplacementChar() {
    // Given a value carrying an unpaired surrogate (reachable via a
    // JSON "\ud800" escape): Spring's UriUtils encodes it as '?' (%3F),
    // while TS encodeURIComponent (after sanitizing) and Go JSON
    // decoding produce U+FFFD (%EF%BF%BD). The Java client must match
    // instead of sending a literal '?' the server never sees from TS.
    io.github.jinganix.webpb.runtime.model.EncodingRequest message =
        new io.github.jinganix.webpb.runtime.model.EncodingRequest();
    message.setWebpbMeta(WebpbMeta.builder().method("GET").path("/x/{id}").build());
    message.setId("a\ud800b");

    assertThat(WebpbUtils.formatUrl(objectMapper, message)).isEqualTo("/x/a%EF%BF%BDb");

    FooRequest query =
        new FooRequest(WebpbMeta.builder().method("GET").path("/search?q={data}").build());
    query.setData("a\udc00b");
    assertThat(WebpbUtils.formatUrl(objectMapper, query)).isEqualTo("/search?q=a%EF%BF%BDb");
  }

  @Test
  @DisplayName("should keep trailing slash of a literal query value")
  void shouldKeepTrailingSlashOfLiteralQueryValue() {
    // Given a template whose literal query value ends with '/':
    // joinPath trims a trailing slash from the path portion only.
    // Trimming the whole URL rewrote ?next=/home/ to ?next=/home,
    // diverging from the TS/Go clients, which send the literal.
    io.github.jinganix.webpb.runtime.model.EncodingRequest message =
        new io.github.jinganix.webpb.runtime.model.EncodingRequest();
    message.setWebpbMeta(WebpbMeta.builder().method("GET").path("/a b/{id}?next=/home/").build());
    message.setId("1");

    // When
    String url = WebpbUtils.formatUrl(objectMapper, message);

    // Then
    assertThat(url).isEqualTo("/a%20b/1?next=/home/");
  }

  @Test
  @DisplayName("should format root path with empty context as slash")
  void shouldFormatRootPathWithEmptyContext() {
    // Given a message for the root path and no context prefix
    io.github.jinganix.webpb.runtime.model.FloatQueryRequest message =
        new io.github.jinganix.webpb.runtime.model.FloatQueryRequest(
            WebpbMeta.builder().method("GET").path("/").build());

    // When
    String url = WebpbUtils.formatUrl(objectMapper, message);

    // Then: trimming the trailing slash must not empty the URL
    assertThat(url).isEqualTo("/");
  }

  @Test
  @DisplayName("should emit collection path segment like Go/TS comma join")
  void shouldEmitCollectionPathSegment() {
    // Given
    io.github.jinganix.webpb.runtime.model.CollectionRequest message =
        new io.github.jinganix.webpb.runtime.model.CollectionRequest()
            .setWebpbMeta(WebpbMeta.builder().method("GET").path("/items/{tags}").build())
            .setTags(List.of("a", "b"));

    // When
    String url = WebpbUtils.formatUrl(objectMapper, message);

    // Then: Go PathValue and TS String(array) join with commas (then encoded).
    assertThat(url).isEqualTo("/items/a%2Cb");
  }

  @Test
  @DisplayName("should emit repeated query parameters for collection fields")
  void shouldEmitRepeatedQueryParametersForCollectionFields() {
    // Given
    io.github.jinganix.webpb.runtime.model.CollectionRequest message =
        new io.github.jinganix.webpb.runtime.model.CollectionRequest().setTags(List.of("a", "b"));

    // When
    String url = WebpbUtils.formatUrl(objectMapper, message);

    // Then
    assertThat(url).isEqualTo("/items?tag=a&tag=b");
  }

  @Test
  @DisplayName("should format keyless query accessor without a null key")
  void shouldFormatKeylessQueryAccessorWithoutNullKey() {
    // Given
    FooRequest request =
        new FooRequest(WebpbMeta.builder().method("GET").path("/items?{id}").build());

    // When
    String url = WebpbUtils.formatUrl(objectMapper, request);

    // Then
    assertThat(url).isEqualTo("/items?123");
  }

  @Test
  @DisplayName("should throw when duplicate keys for single-value field")
  void shouldThrowWhenDuplicateKeysForSingleValueField() {
    // Given
    Map<String, List<String>> map = Map.of("id", List.of("1", "2"));

    // When / Then
    assertThatThrownBy(() -> WebpbUtils.updateMessage(new FooRequest(), map))
        .isInstanceOf(IllegalArgumentException.class);
  }

  @Test
  @DisplayName("should serialize message when webpb message is provided")
  void shouldSerializeMessageWhenWebpbMessageIsProvided() {
    // When / Then
    assertThat(WebpbUtils.serialize(new FooRequest())).isEqualTo("{\"data\":\"data123\"}");
  }

  @Test
  @DisplayName("should deserialize message when json string is provided")
  void shouldDeserializeMessageWhenJsonStringIsProvided() {
    // When
    FooRequest message = WebpbUtils.deserialize("{\"data\":\"data123\"}", FooRequest.class);

    // Then
    assertThat(message.getData()).isEqualTo("data123");
  }

  @Test
  @DisplayName("should isolate context cache when same class has different meta")
  void shouldIsolateContextCacheWhenSameClassHasDifferentMeta() {
    // Given no cache clearing between requests with different meta
    FooRequest defaultRequest = new FooRequest();
    FooRequest customRequest =
        new FooRequest(WebpbMeta.builder().method("GET").path("/other/{id}").build());

    // When
    String defaultUrl = WebpbUtils.formatUrl(null, objectMapper, defaultRequest);
    String customUrl = WebpbUtils.formatUrl(null, objectMapper, customRequest);
    String defaultUrlAgain = WebpbUtils.formatUrl(null, objectMapper, new FooRequest());

    // Then each meta resolves its own path without cross-contamination
    assertThat(defaultUrl).isEqualTo("/domain/123/action?p=true&size=20&page=10");
    assertThat(customUrl).isEqualTo("/other/123");
    assertThat(defaultUrlAgain).isEqualTo(defaultUrl);
    assertThat(WebpbUtils.getContext(defaultRequest).getPath()).contains("/domain/");
    assertThat(WebpbUtils.getContext(customRequest).getPath()).isEqualTo("/other/{id}");
  }

  @Test
  @DisplayName("should encode path segment when value contains special characters")
  void shouldEncodePathSegmentWhenValueContainsSpecialCharacters() {
    // Given
    FooRequest request =
        new FooRequest(WebpbMeta.builder().method("GET").path("/files/{data}").build())
            .setData("a b/\u4e2d\u6587");

    // When
    String url = WebpbUtils.formatUrl(null, objectMapper, request);

    // Then space, slash and Chinese are percent-encoded as a single segment
    assertThat(url).isEqualTo("/files/a%20b%2F%E4%B8%AD%E6%96%87");
  }

  @Test
  @DisplayName("should encode query value when value contains special characters")
  void shouldEncodeQueryValueWhenValueContainsSpecialCharacters() {
    // Given
    FooRequest request =
        new FooRequest(WebpbMeta.builder().method("GET").path("/search?q={data}").build())
            .setData("a b&c\u4e2d\u6587");

    // When
    String url = WebpbUtils.formatUrl(null, objectMapper, request);

    // Then space, ampersand and Chinese are percent-encoded in query value
    assertThat(url).isEqualTo("/search?q=a%20b%26c%E4%B8%AD%E6%96%87");
  }
}
