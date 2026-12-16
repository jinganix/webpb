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

import io.github.jinganix.webpb.runtime.model.FloatQueryRequest;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.ObjectMapper;

/** Floating point path/query values must spell like TS String(number). */
@DisplayName("FloatPathFormatting")
class FloatPathFormattingTest {

  private final ObjectMapper objectMapper = WebpbUtils.createUrlObjectMapper();

  private String format(double score) {
    FloatQueryRequest request = new FloatQueryRequest().setScore(score).setRatio((float) score);
    return WebpbUtils.formatUrl(objectMapper, request);
  }

  @Test
  @DisplayName("should render plain notation for ordinary magnitudes")
  void shouldRenderPlainNotation() {
    // Double.toString switches to scientific notation here (1.5E7);
    // TS String(15000000) and the Go runtime render plain digits.
    assertThat(format(1.5e7)).isEqualTo("/x/15000000?r=15000000");
    assertThat(format(12345678.0)).isEqualTo("/x/12345678?r=12345678");
    assertThat(format(1e-5)).isEqualTo("/x/0.00001?r=0.00001");
    assertThat(format(1e20)).isEqualTo("/x/100000000000000000000?r=100000000000000000000");
    assertThat(format(2.5)).isEqualTo("/x/2.5?r=2.5");
    assertThat(format(0.1)).isEqualTo("/x/0.1?r=0.1");
  }

  @Test
  @DisplayName("should render exponential notation only outside the JS range")
  void shouldRenderExponentialOutsideRange() {
    assertThat(format(1e21)).isEqualTo("/x/1e%2B21?r=1e%2B21");
    assertThat(format(1e-7)).isEqualTo("/x/1e-7?r=1e-7");
  }

  @Test
  @DisplayName("should render tiniest subnormals with JS/Go shortest digits")
  void shouldRenderTinySubnormals() {
    // Double.toString gives 4.9E-324 / 9.9E-324 for the two smallest
    // subnormals, but JS String and Go FormatFloat choose the shorter
    // round-tripping digit (5e-324 / 1e-323). Float.MIN_VALUE is the
    // same story against Go float32 formatting (1e-45, not 1.4e-45).
    assertThat(format(Double.MIN_VALUE)).isEqualTo("/x/5e-324?r=0");
    assertThat(format(Double.longBitsToDouble(2L))).isEqualTo("/x/1e-323?r=0");
    FloatQueryRequest request = new FloatQueryRequest().setScore(2.5).setRatio(Float.MIN_VALUE);
    assertThat(WebpbUtils.formatUrl(objectMapper, request)).isEqualTo("/x/2.5?r=1e-45");
  }

  @Test
  @DisplayName("should render negative zero as 0 like JS String(-0)")
  void shouldRenderNegativeZeroAsZero() {
    assertThat(format(-0.0)).isEqualTo("/x/0?r=0");
  }
}
