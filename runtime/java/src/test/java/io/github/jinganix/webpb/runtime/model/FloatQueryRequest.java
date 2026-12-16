package io.github.jinganix.webpb.runtime.model;

import com.fasterxml.jackson.annotation.JsonIgnore;
import io.github.jinganix.webpb.runtime.WebpbMessage;
import io.github.jinganix.webpb.runtime.WebpbMeta;
import lombok.Getter;
import lombok.Setter;
import lombok.experimental.Accessors;

/** Test request with floating point path/query fields. */
@Accessors(chain = true)
@Getter
@Setter
public class FloatQueryRequest implements WebpbMessage {

  @JsonIgnore
  private WebpbMeta webpbMeta =
      WebpbMeta.builder().method("GET").path("/x/{score}?r={ratio}").build();

  private Double score;
  private Float ratio;

  public FloatQueryRequest() {}

  public FloatQueryRequest(WebpbMeta webpbMeta) {
    this.webpbMeta = webpbMeta;
  }

  @Override
  public WebpbMeta webpbMeta() {
    return webpbMeta;
  }
}
