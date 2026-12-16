/*
 * Copyright (c) 2020 The Webpb Authors, All Rights Reserved.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 * https://github.com/jinganix/webpb
 */

package io.github.jinganix.webpb.runtime.model;

import com.fasterxml.jackson.annotation.JsonIgnore;
import io.github.jinganix.webpb.runtime.WebpbMessage;
import io.github.jinganix.webpb.runtime.WebpbMeta;
import lombok.Getter;
import lombok.Setter;
import lombok.experimental.Accessors;

/** Test class whose literal path/query text contains URI-illegal characters. */
@Accessors(chain = true)
@Getter
@Setter
public class UriLiteralRequest implements WebpbMessage {

  @JsonIgnore
  private WebpbMeta webpbMeta = WebpbMeta.builder().method("GET").path("/a|b/{id}?q=e\\f").build();

  private String id;

  public UriLiteralRequest() {}

  @Override
  public WebpbMeta webpbMeta() {
    return webpbMeta;
  }
}
