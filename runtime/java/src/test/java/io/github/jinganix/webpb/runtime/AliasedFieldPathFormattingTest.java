package io.github.jinganix.webpb.runtime;

import static org.assertj.core.api.Assertions.assertThat;

import com.fasterxml.jackson.annotation.JsonProperty;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

@DisplayName("aliased field path formatting")
class AliasedFieldPathFormattingTest {

  /** A generated message whose field_annotation renames the wire key. */
  public static class AliasedRequest implements WebpbMessage {

    @JsonProperty("a")
    private String value;

    public String getValue() {
      return value;
    }

    public AliasedRequest setValue(String value) {
      this.value = value;
      return this;
    }

    @Override
    public WebpbMeta webpbMeta() {
      return WebpbMeta.builder().method("GET").path("/x/{value}?q={value}").build();
    }
  }

  @Test
  @DisplayName("formats path and query placeholders by field name, not wire alias")
  void formatsPathAndQueryByFieldName() {
    AliasedRequest request = new AliasedRequest().setValue("hi there");
    assertThat(WebpbUtils.formatUrl(request)).isEqualTo("/x/hi%20there?q=hi%20there");
  }

  @Test
  @DisplayName("binds path and query variables by field name, not wire alias")
  void bindsVariablesByFieldName() {
    AliasedRequest request = new AliasedRequest();
    AliasedRequest updated =
        WebpbUtils.updateMessage(request, Map.of("value", List.of("from-url")));
    assertThat(updated.getValue()).isEqualTo("from-url");
  }

  @Test
  @DisplayName("keeps wire aliases in transport serialization")
  void keepsWireAliasesInTransport() {
    assertThat(WebpbUtils.serialize(new AliasedRequest().setValue("hi")))
        .contains("\"a\"")
        .doesNotContain("\"value\"");
  }
}
