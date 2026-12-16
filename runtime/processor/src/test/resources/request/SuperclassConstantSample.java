import io.github.jinganix.webpb.runtime.WebpbMessage;
import io.github.jinganix.webpb.runtime.WebpbMeta;
import io.github.jinganix.webpb.runtime.mvc.WebpbRequestMapping;

interface ConflictingRouteConstants {
  String WEBPB_METHOD = "POST";
  String WEBPB_PATH = "/interface-route";
}

class RouteBase implements WebpbMessage {
  public static final String WEBPB_METHOD = "GET";
  public static final String WEBPB_PATH = "/parent-route";
  public static final WebpbMeta WEBPB_META =
      WebpbMeta.builder().method(WEBPB_METHOD).path(WEBPB_PATH).build();

  @Override
  public WebpbMeta webpbMeta() {
    return WEBPB_META;
  }
}

class RouteChild extends RouteBase implements ConflictingRouteConstants {}

public class SuperclassConstantSample {

  @WebpbRequestMapping
  void sample(RouteChild request) {}
}
