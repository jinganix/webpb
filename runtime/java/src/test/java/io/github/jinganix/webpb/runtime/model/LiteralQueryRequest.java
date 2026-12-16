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
 * https://github.com/jinganix/webpb
 */

package io.github.jinganix.webpb.runtime.model;

import com.fasterxml.jackson.annotation.JsonIgnore;
import io.github.jinganix.webpb.runtime.WebpbMessage;
import io.github.jinganix.webpb.runtime.WebpbMeta;
import lombok.Getter;
import lombok.Setter;
import lombok.experimental.Accessors;

/** Test class with a literal query value containing "//" (a URL template). */
@Accessors(chain = true)
@Getter
@Setter
public class LiteralQueryRequest implements WebpbMessage {

  @JsonIgnore
  private WebpbMeta webpbMeta = WebpbMeta.builder().method("GET").path("/cb?u=https://a/b").build();

  public LiteralQueryRequest() {}

  @Override
  public WebpbMeta webpbMeta() {
    return webpbMeta;
  }
}
