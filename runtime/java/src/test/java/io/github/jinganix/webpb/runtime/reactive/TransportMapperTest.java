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

package io.github.jinganix.webpb.runtime.reactive;

import static org.assertj.core.api.Assertions.assertThat;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

@DisplayName("TransportMapper")
class TransportMapperTest {

  @Test
  @DisplayName("should return null content type when mapper declares none")
  void shouldReturnNullContentTypeWhenMapperDeclaresNone() {
    // Given
    TransportMapper mapper =
        new TransportMapper() {
          @Override
          public String writeValue(Object value) {
            return String.valueOf(value);
          }

          @Override
          public <T> T readValue(byte[] src, Class<T> valueType) {
            return null;
          }
        };

    // When / Then
    assertThat(mapper.contentType()).isNull();
  }
}
