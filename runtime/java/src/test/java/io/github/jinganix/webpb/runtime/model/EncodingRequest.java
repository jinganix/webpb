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

package io.github.jinganix.webpb.runtime.model;

import com.fasterxml.jackson.annotation.JsonIgnore;
import io.github.jinganix.webpb.runtime.WebpbMessage;
import io.github.jinganix.webpb.runtime.WebpbMeta;
import lombok.Getter;
import lombok.Setter;
import lombok.experimental.Accessors;

/** Test class for path/query percent-encoding parity with TS and Go. */
@Accessors(chain = true)
@Getter
@Setter
public class EncodingRequest implements WebpbMessage {

  @JsonIgnore
  private WebpbMeta webpbMeta = WebpbMeta.builder().method("GET").path("/x/{id}?q={q}").build();

  private String id;
  private String q;

  public EncodingRequest() {}

  @Override
  public WebpbMeta webpbMeta() {
    return webpbMeta;
  }
}
