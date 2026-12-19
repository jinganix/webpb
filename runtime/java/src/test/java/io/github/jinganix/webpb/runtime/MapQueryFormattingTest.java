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

import io.github.jinganix.webpb.runtime.model.MapQueryRequest;
import java.util.LinkedHashMap;
import java.util.Map;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.ObjectMapper;

/** Map query entries expand to repeated key=k,v parameters like TS and Go. */
@DisplayName("MapQueryFormatting")
class MapQueryFormattingTest {

  private final ObjectMapper objectMapper = WebpbUtils.createUrlObjectMapper();

  @Test
  @DisplayName("should expand map entries sorted into repeated parameters")
  void shouldExpandMapEntriesSortedIntoRepeatedParameters() {
    Map<String, String> sort = new LinkedHashMap<>();
    sort.put("b", "asc");
    sort.put("a", "desc");
    MapQueryRequest request = new MapQueryRequest().setSort(sort);
    assertThat(WebpbUtils.formatUrl(objectMapper, request))
        .isEqualTo("/x?sort=a%2Cdesc&sort=b%2Casc");
  }

  @Test
  @DisplayName("should emit key only for empty map value")
  void shouldEmitKeyOnlyForEmptyMapValue() {
    Map<String, String> sort = new LinkedHashMap<>();
    sort.put("a", "");
    MapQueryRequest request = new MapQueryRequest().setSort(sort);
    assertThat(WebpbUtils.formatUrl(objectMapper, request)).isEqualTo("/x?sort=a");
  }
}
