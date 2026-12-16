/*
 * Copyright (c) 2020 The Webpb Authors, All Rights Reserved.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     https://github.com/jinganix/webpb
 */

package io.github.jinganix.webpb.runtime;

import static org.assertj.core.api.Assertions.assertThat;

import io.github.jinganix.webpb.runtime.model.NestedListQueryRequest;
import java.util.List;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.ObjectMapper;

/** Nested array query elements join flat like TS String(array). */
@DisplayName("NestedArrayQueryFormatting")
class NestedArrayQueryFormattingTest {

  private final ObjectMapper objectMapper = WebpbUtils.createUrlObjectMapper();

  @Test
  @DisplayName("should join nested array elements with commas")
  void shouldJoinNestedArrayElementsWithCommas() {
    // Each row is itself an array (e.g. byte values of a repeated bytes
    // field): TS String([[1,2],[3]]) is "1,2" per element, matching the
    // Go runtime. Java used to render the nested array as "" and drop
    // the element from the parameter entirely.
    NestedListQueryRequest request =
        new NestedListQueryRequest().setRows(List.of(List.of(1, 2), List.of(3)));
    assertThat(WebpbUtils.formatUrl(objectMapper, request)).isEqualTo("/x?q=1%2C2&q=3");
  }
}
