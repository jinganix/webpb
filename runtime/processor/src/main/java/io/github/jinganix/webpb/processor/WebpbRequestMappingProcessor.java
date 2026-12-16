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

package io.github.jinganix.webpb.processor;

import com.sun.tools.javac.code.Symbol.TypeSymbol;
import com.sun.tools.javac.code.Symbol.VarSymbol;
import com.sun.tools.javac.tree.JCTree;
import com.sun.tools.javac.tree.JCTree.JCAnnotation;
import com.sun.tools.javac.tree.JCTree.JCCompilationUnit;
import com.sun.tools.javac.tree.JCTree.JCExpression;
import com.sun.tools.javac.tree.JCTree.JCMethodDecl;
import java.util.ArrayList;
import java.util.Locale;
import java.util.Set;
import javax.annotation.processing.SupportedAnnotationTypes;
import javax.annotation.processing.SupportedSourceVersion;
import javax.lang.model.SourceVersion;

/** Process the WebpbRequestMapping and transform it to Spring RequestMapping. */
@SupportedAnnotationTypes(Const.WebpbRequestMapping)
@SupportedSourceVersion(SourceVersion.RELEASE_21)
public class WebpbRequestMappingProcessor extends AbstractWebpbMappingProcessor {

  private static final String SPRING_WEB_BIND = "org.springframework.web.bind.annotation";

  private static final Set<String> REQUEST_METHODS =
      Set.of("GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS", "TRACE");

  @Override
  protected String sourceAnnotationName() {
    return Const.WebpbRequestMapping;
  }

  @Override
  protected String missingMessageError() {
    return "Should specify a message for WebpbRequestMapping";
  }

  @Override
  protected JCAnnotation transformWebpbAnnotation(
      JCCompilationUnit unit, JCMethodDecl method, JCAnnotation annotation) {
    ArrayList<JCExpression> args = new ArrayList<>();
    copyPassthroughArgs(annotation, args, Const.MESSAGE_ATTRIBUTE);
    return replaceAnnotation(unit, method, annotation, "RequestMapping", SPRING_WEB_BIND, args);
  }

  @Override
  protected void enrichFromMessage(
      JCCompilationUnit unit, TypeSymbol messageSymbol, ArrayList<JCExpression> args) {
    // WEBPB_METHOD may be inherited from a superclass/interface when the
    // parameter is a hand-written subclass of a generated message.
    // An explicit user method wins over the message method, like an
    // explicit path wins below: appending the message method anyway
    // would emit a duplicate annotation attribute that does not compile.
    VarSymbol varSymbol =
        hasExplicitMethod(args)
            ? null
            : findInheritedConstantField(messageSymbol, Const.WEBPB_METHOD);
    if (varSymbol != null) {
      Object method = varSymbol.getConstValue();
      // Generators emit "" when the proto message sets no method; that
      // is unset (no method restriction), not an unknown method.
      if (method != null
          && !method.toString().isEmpty()
          && !REQUEST_METHODS.contains(method.toString().toUpperCase(Locale.ROOT))) {
        // Splicing an arbitrary token into RequestMethod.<METHOD>
        // would emit uncompilable code (e.g. "GE T" or a custom
        // method with no Spring constant); fail with a clear error.
        logError(
            "Unknown HTTP method \""
                + method
                + "\" in "
                + messageSymbol.getSimpleName()
                + ": must be one of GET, POST, PUT, DELETE, PATCH, HEAD, OPTIONS, TRACE");
        return;
      }
      if (method != null && !method.toString().isEmpty()) {
        args.add(
            treeMaker()
                .Assign(
                    treeMaker().Ident(names().fromString("method")),
                    treeMaker()
                        .Select(
                            treeMaker().Ident(names().fromString("RequestMethod")),
                            // RequestMethod constants are uppercase; a
                            // hand-written "get" would not compile.
                            names().fromString(method.toString().toUpperCase(Locale.ROOT)))));
        addImport(unit, SPRING_WEB_BIND, "RequestMethod");
      }
    }
    if (hasExplicitValueOrPath(args)) {
      if (hasConflictingValueAndPath(args)) {
        logError("Conflicting value and path in WebpbRequestMapping");
      }
      return;
    }
    String path = webpbMappingPath(messageSymbol);
    if (path != null) {
      args.add(
          treeMaker()
              .Assign(treeMaker().Ident(names().fromString("path")), treeMaker().Literal(path)));
    }
  }

  private static boolean hasExplicitMethod(ArrayList<JCExpression> args) {
    for (JCExpression arg : args) {
      if (arg instanceof JCTree.JCAssign assign
          && assign.lhs instanceof JCTree.JCIdent ident
          && "method".equals(ident.name.toString())) {
        return true;
      }
    }
    return false;
  }

  private static boolean hasExplicitValueOrPath(ArrayList<JCExpression> args) {
    for (JCExpression arg : args) {
      if (!(arg instanceof JCTree.JCAssign assign)) {
        return true;
      }
      if (assign.lhs instanceof JCTree.JCIdent ident) {
        String name = ident.name.toString();
        if ("value".equals(name) || "path".equals(name)) {
          return true;
        }
      }
    }
    return false;
  }

  private static boolean hasConflictingValueAndPath(ArrayList<JCExpression> args) {
    String value = null;
    String path = null;
    boolean hasValue = false;
    boolean hasPath = false;
    for (JCExpression arg : args) {
      if (!(arg instanceof JCTree.JCAssign assign)) {
        value = arg.toString();
        hasValue = true;
        continue;
      }
      if (assign.lhs instanceof JCTree.JCIdent ident) {
        String name = ident.name.toString();
        if ("value".equals(name)) {
          value = assign.rhs.toString();
          hasValue = true;
        } else if ("path".equals(name)) {
          path = assign.rhs.toString();
          hasPath = true;
        }
      }
    }
    return hasValue && hasPath && value != null && path != null && !value.equals(path);
  }
}
