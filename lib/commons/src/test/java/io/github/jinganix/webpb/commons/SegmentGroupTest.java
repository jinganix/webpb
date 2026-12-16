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

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

@DisplayName("SegmentGroup")
class SegmentGroupTest {

  @Test
  @DisplayName("should reject control characters in template")
  void shouldRejectControlCharactersInTemplate() {
    assertThatThrownBy(() -> SegmentGroup.of("/a\tb/{v}"))
        .isInstanceOf(IllegalArgumentException.class);
    assertThatThrownBy(() -> SegmentGroup.of("/x/{v}?q=a\nb"))
        .isInstanceOf(IllegalArgumentException.class);
  }

  @Test
  @DisplayName("should reject bare percent in template")
  void shouldRejectBarePercentInTemplate() {
    // A '%' that is not a two-hex-digit escape is malformed URL
    // text: URI.create rejects the joined URL, so reject it at
    // parse time. Valid escapes (%25, %41, %23) stay legal.
    assertThatThrownBy(() -> SegmentGroup.of("/100%/{v}"))
        .isInstanceOf(IllegalArgumentException.class);
    assertThatThrownBy(() -> SegmentGroup.of("/x/{v}?q=%2"))
        .isInstanceOf(IllegalArgumentException.class);
    assertThat(SegmentGroup.of("/%25/{v}")).isNotNull();
    assertThat(SegmentGroup.of("/x/{v}?q=%41")).isNotNull();
  }

  @Test
  @DisplayName("should reject query key colliding with path variable")
  void shouldRejectQueryKeyCollidingWithPathVariable() {
    // Path variables and query parameters merge into one lookup map in
    // WebpbUtils.updateMessage, so ?id={q} beside /x/{id} would read
    // the path value into field q.
    assertThatThrownBy(() -> SegmentGroup.of("/x/{id}?id={q}"))
        .isInstanceOf(IllegalArgumentException.class);
    assertThatThrownBy(() -> SegmentGroup.of("/x/{id}?{id}"))
        .isInstanceOf(IllegalArgumentException.class);
    // Literal segments never read the map; distinct keys are fine.
    assertThat(SegmentGroup.of("/x/{id}?id=1").getQuerySegments()).hasSize(1);
    assertThat(SegmentGroup.of("/x/{id}?u={id}").getQuerySegments()).hasSize(1);
  }

  @Test
  @DisplayName("should reject duplicate query keys")
  void shouldRejectDuplicateQueryKeys() {
    // Two accessor segments under one key can never bind in
    // WebpbUtils.updateMessage, which reads one parameter list per key.
    assertThatThrownBy(() -> SegmentGroup.of("/x/{v}?w={w}&w={v}"))
        .isInstanceOf(IllegalArgumentException.class);
    assertThatThrownBy(() -> SegmentGroup.of("/x/{v}?w={w}&w={w}"))
        .isInstanceOf(IllegalArgumentException.class);
    // Flag-only segments carry no key and may repeat.
    assertThat(SegmentGroup.of("/x/{v}?debug&debug").getQuerySegments()).hasSize(2);
  }

  @Test
  @DisplayName("should reject empty query value segment")
  void shouldRejectEmptyQueryValueSegment() {
    // A key-less literal ending in '=' (?q=) cannot be rendered by the
    // TS client; mirror the Go commons rejection.
    assertThatThrownBy(() -> SegmentGroup.of("/x/{v}?q="))
        .isInstanceOf(IllegalArgumentException.class);
    assertThatThrownBy(() -> SegmentGroup.of("/x/{v}?="))
        .isInstanceOf(IllegalArgumentException.class);
    // Flag form and keyed values stay valid.
    assertThat(SegmentGroup.of("/x/{v}?q").getQuerySegments()).hasSize(1);
    assertThat(SegmentGroup.of("/x/{v}?q=a=").getQuerySegments()).hasSize(1);
  }

  @Test
  @DisplayName("should return empty group when path is null")
  void shouldReturnEmptyGroupWhenPathIsNull() {
    // When
    SegmentGroup group = SegmentGroup.of(null);

    // Then
    assertThat(group.isEmpty()).isTrue();
    assertThat(group.getSuffix()).isEmpty();
  }

  @Test
  @DisplayName("should return empty group when path is empty")
  void shouldReturnEmptyGroupWhenPathIsEmpty() {
    // When
    SegmentGroup group = SegmentGroup.of("");

    // Then
    assertThat(group.isEmpty()).isTrue();
    assertThat(group.getSuffix()).isEmpty();
  }

  @Test
  @DisplayName("should return empty group with slash suffix when path is /")
  void shouldReturnEmptyGroupWithSlashSuffixWhenPathIsSlash() {
    // When
    SegmentGroup group = SegmentGroup.of("/");

    // Then
    assertThat(group.isEmpty()).isTrue();
    assertThat(group.getSuffix()).isEqualTo("/");
  }

  @Test
  @DisplayName("should parse adjacent placeholders in one path segment")
  void shouldParseAdjacentPlaceholders() {
    // When: {a}.{b} is two placeholders, not one greedy match whose
    // accessor would be "a}.{b".
    SegmentGroup group = SegmentGroup.of("/x/{a}.{b}{c}");

    // Then
    assertThat(group.getPathSegments()).hasSize(3);
    assertThat(group.getPathSegments().get(0))
        .extracting("accessor", "prefix", "value")
        .containsExactly(true, "/x/", "a");
    assertThat(group.getPathSegments().get(1))
        .extracting("accessor", "prefix", "value")
        .containsExactly(true, ".", "b");
    assertThat(group.getPathSegments().get(2))
        .extracting("accessor", "prefix", "value")
        .containsExactly(true, "", "c");
    assertThat(group.getSuffix()).isEmpty();
  }

  @Test
  @DisplayName("should parse path segments when url contains path")
  void shouldParsePathSegmentsWhenUrlContainsPath() {
    // When
    SegmentGroup group = SegmentGroup.of("/{a}/b{c}/{d}e/f{g.h}i/j");

    // Then
    assertThat(group.getPathSegments()).hasSize(4);
    assertThat(group.getQuerySegments()).isEmpty();
    assertThat(group.getSuffix()).isEqualTo("i/j");

    assertThat(group.getPathSegments().get(0))
        .extracting("accessor", "prefix", "key", "value")
        .containsExactly(true, "/", null, "a");

    assertThat(group.getPathSegments().get(1))
        .extracting("accessor", "prefix", "key", "value")
        .containsExactly(true, "/b", null, "c");

    assertThat(group.getPathSegments().get(2))
        .extracting("accessor", "prefix", "key", "value")
        .containsExactly(true, "/", null, "d");

    assertThat(group.getPathSegments().get(3))
        .extracting("accessor", "prefix", "key", "value")
        .containsExactly(true, "e/f", null, "g.h");
  }

  @Test
  @DisplayName("should keep slash in literal query values as one segment")
  void shouldKeepSlashInLiteralQueryValuesAsOneSegment() {
    // When
    SegmentGroup group = SegmentGroup.of("/x?format=text/plain&u=https://a/b");

    // Then
    assertThat(group.getQuerySegments()).hasSize(2);
    assertThat(group.getQuerySegments().get(0).getValue()).isEqualTo("text/plain");
    assertThat(group.getQuerySegments().get(1).getValue()).isEqualTo("https://a/b");
  }

  @Test
  @DisplayName("should parse query-only url with leading slash")
  void shouldParseQueryOnlyUrlWithLeadingSlash() {
    // When
    SegmentGroup group = SegmentGroup.of("/foo={bar}&baz=text/plain");

    // Then
    assertThat(group.getQuerySegments()).hasSize(2);
    assertThat(group.getQuerySegments().get(0).getKey()).isEqualTo("foo");
    assertThat(group.getQuerySegments().get(1).getValue()).isEqualTo("text/plain");
  }

  @Test
  @DisplayName("should parse query segments when url contains query")
  void shouldParseQuerySegmentsWhenUrlContainsQuery() {
    // When
    SegmentGroup group = SegmentGroup.of("a={b}&c={d.e}");

    // Then
    assertThat(group.getPathSegments()).isEmpty();
    assertThat(group.getQuerySegments()).hasSize(2);
    assertThat(group.getSuffix()).isEqualTo("");

    assertThat(group.getQuerySegments().get(0))
        .extracting("accessor", "prefix", "key", "value")
        .containsExactly(true, null, "a", "b");

    assertThat(group.getQuerySegments().get(1))
        .extracting("accessor", "prefix", "key", "value")
        .containsExactly(true, null, "c", "d.e");
  }

  @Test
  @DisplayName("should parse dotted and dashed query keys")
  void shouldParseDottedAndDashedQueryKeys() {
    // When
    SegmentGroup group = SegmentGroup.of("a.b={b}&user-id={c}");

    // Then
    assertThat(group.getQuerySegments()).hasSize(2);
    assertThat(group.getQuerySegments().get(0))
        .extracting("accessor", "key", "value")
        .containsExactly(true, "a.b", "b");
    assertThat(group.getQuerySegments().get(1))
        .extracting("accessor", "key", "value")
        .containsExactly(true, "user-id", "c");
  }

  @Test
  @DisplayName("should parse empty-key placeholders and bracket query keys")
  void shouldParseEmptyKeyAndBracketQueryKeys() {
    // When
    SegmentGroup group = SegmentGroup.of("/x?={v}&ids[]={ids}&debug");

    // Then
    assertThat(group.getQuerySegments()).hasSize(3);
    assertThat(group.getQuerySegments().get(0))
        .extracting("accessor", "key", "value")
        .containsExactly(true, "", "v");
    assertThat(group.getQuerySegments().get(1))
        .extracting("accessor", "key", "value")
        .containsExactly(true, "ids[]", "ids");
    assertThat(group.getQuerySegments().get(2))
        .extracting("accessor", "key", "value")
        .containsExactly(false, null, "debug");
  }

  @Test
  @DisplayName("should keep query segments when url contains a second ?")
  void shouldKeepQuerySegmentsWhenUrlContainsSecondQuestionMark() {
    // When
    SegmentGroup group = SegmentGroup.of("/x?a={a}?b={b}");

    // Then
    assertThat(group.getQuerySegments()).hasSize(2);
    assertThat(group.getQuerySegments().get(0))
        .extracting("accessor", "key", "value")
        .containsExactly(true, "a", "a");
    assertThat(group.getQuerySegments().get(1))
        .extracting("accessor", "key", "value")
        .containsExactly(true, "b", "b");
  }

  @Test
  @DisplayName("should reject unbalanced braces like the Go SegmentGroup")
  void shouldRejectUnbalancedBraces() {
    assertThatThrownBy(() -> SegmentGroup.of("/x/{v")).isInstanceOf(IllegalArgumentException.class);
    assertThatThrownBy(() -> SegmentGroup.of("/x/v}")).isInstanceOf(IllegalArgumentException.class);
  }

  @Test
  @DisplayName("should reject a placeholder embedded in a query value like the Go SegmentGroup")
  void shouldRejectEmbeddedQueryPlaceholder() {
    // A placeholder inside a larger query value is not a whole-value
    // accessor; generators reject it at codegen, and the runtime must
    // not silently emit the literal braces for hand-written metas.
    assertThatThrownBy(() -> SegmentGroup.of("/x?q=pre{v}"))
        .isInstanceOf(IllegalArgumentException.class);
    assertThatThrownBy(() -> SegmentGroup.of("/x?q={v}post"))
        .isInstanceOf(IllegalArgumentException.class);
    // Whole-value placeholders stay accepted.
    SegmentGroup.of("/x?q={v}");
  }

  @Test
  @DisplayName("should reject a fragment like the Go SegmentGroup")
  void shouldRejectFragment() {
    assertThatThrownBy(() -> SegmentGroup.of("/x/{id}#frag"))
        .isInstanceOf(IllegalArgumentException.class);
    // Percent-encoded '#' stays a literal.
    SegmentGroup.of("/x/{id}%23frag");
  }

  @Test
  @DisplayName("should reject an empty segment in the path portion like the Go SegmentGroup")
  void shouldRejectEmptySegmentInPath() {
    assertThatThrownBy(() -> SegmentGroup.of("/a//b")).isInstanceOf(IllegalArgumentException.class);
    assertThatThrownBy(() -> SegmentGroup.of("//")).isInstanceOf(IllegalArgumentException.class);
    assertThatThrownBy(() -> SegmentGroup.of("/a//b?u=https://a/b"))
        .isInstanceOf(IllegalArgumentException.class);
    // A "//" in a literal query value or a scheme URL is not an empty
    // path segment.
    SegmentGroup.of("/cb?u=https://a/b");
    SegmentGroup.of("https://abc/x");
  }

  @Test
  @DisplayName("should parse path and query segments when url contains both")
  void shouldParsePathAndQuerySegmentsWhenUrlContainsBoth() {
    // When
    SegmentGroup group = SegmentGroup.of("a/{b}/c?e={f}&g=h&i={j}");

    // Then
    assertThat(group.getPathSegments()).hasSize(1);
    assertThat(group.getQuerySegments()).hasSize(3);
    assertThat(group.getSuffix()).isEqualTo("/c");

    assertThat(group.getPathSegments().get(0))
        .extracting("accessor", "prefix", "key", "value")
        .containsExactly(true, "a/", null, "b");

    assertThat(group.getQuerySegments().get(0))
        .extracting("accessor", "prefix", "key", "value")
        .containsExactly(true, null, "e", "f");

    assertThat(group.getQuerySegments().get(1))
        .extracting("accessor", "prefix", "key", "value")
        .containsExactly(false, null, "g", "h");

    assertThat(group.getQuerySegments().get(2))
        .extracting("accessor", "prefix", "key", "value")
        .containsExactly(true, null, "i", "j");
  }
}
