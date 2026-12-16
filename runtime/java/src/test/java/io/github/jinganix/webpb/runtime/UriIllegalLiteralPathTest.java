/*
 * Copyright (c) 2020 The Webpb Authors, All Rights Reserved.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 * https://github.com/jinganix/webpb
 */

package io.github.jinganix.webpb.runtime;

import static org.assertj.core.api.Assertions.assertThat;

import io.github.jinganix.webpb.runtime.model.UriLiteralRequest;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.ObjectMapper;

/**
 * Literal path text may contain characters URI.create rejects raw ('|', '\\', '^', ...): every
 * generator accepts them and the TS client percent-encodes them, so the Java runtime must encode
 * them too instead of failing with "Invalid meta".
 */
class UriIllegalLiteralPathTest {

  private final ObjectMapper objectMapper = WebpbUtils.createUrlObjectMapper();

  @Test
  void acceptsUriIllegalLiteralCharacters() {
    assertThat(WebpbUtils.isValidPath("/a|b/{id}")).isTrue();
    assertThat(WebpbUtils.isValidPath("/a\\b/{id}")).isTrue();
    assertThat(WebpbUtils.isValidPath("/x^y`z/{id}")).isTrue();
    assertThat(WebpbUtils.isValidPath("/a<b>/{id}")).isTrue();
  }

  @Test
  void formatUrlEncodesUriIllegalLiteralCharacters() {
    UriLiteralRequest request = new UriLiteralRequest().setId("42");
    assertThat(WebpbUtils.formatUrl(objectMapper, request)).isEqualTo("/a%7Cb/42?q=e%5Cf");
  }
}
