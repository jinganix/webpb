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

import static com.google.testing.compile.CompilationSubject.assertThat;
import static com.google.testing.compile.Compiler.javac;
import static com.google.testing.compile.JavaFileObjects.forResource;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.google.testing.compile.Compilation;
import javax.annotation.processing.Messager;
import javax.annotation.processing.ProcessingEnvironment;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

@DisplayName("WebpbRequestMappingProcessor")
class WebpbRequestMappingProcessorTest {

  @Test
  @DisplayName("should compile successfully when processing sample1")
  void shouldCompileSuccessfullyWhenProcessingSample1() {
    // When
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/Sample1.java"));

    // Then
    assertThat(compilation).succeeded();
  }

  @Test
  @DisplayName("should compile successfully when processing sample2")
  void shouldCompileSuccessfullyWhenProcessingSample2() {
    // When
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/Sample2.java"));

    // Then
    assertThat(compilation).succeeded();
  }

  @Test
  @DisplayName("should compile successfully when processing sample3")
  void shouldCompileSuccessfullyWhenProcessingSample3() {
    // When
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/Sample3.java"));

    // Then
    assertThat(compilation).succeeded();
  }

  @Test
  @DisplayName("should compile successfully when processing sample4")
  void shouldCompileSuccessfullyWhenProcessingSample4() {
    // When
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/Sample4.java"));

    // Then
    assertThat(compilation).succeeded();
  }

  @Test
  @DisplayName("should compile successfully when processing sample5")
  void shouldCompileSuccessfullyWhenProcessingSample5() {
    // When
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/Sample5.java"));

    // Then
    assertThat(compilation).succeeded();
  }

  @Test
  @DisplayName("should compile successfully when processing sample6")
  void shouldCompileSuccessfullyWhenProcessingSample6() {
    // When
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/Sample6.java"));

    // Then
    assertThat(compilation).succeeded();
  }

  @Test
  @DisplayName("should compile successfully when processing sample7")
  void shouldCompileSuccessfullyWhenProcessingSample7() {
    // When
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/Sample7.java"));

    // Then
    assertThat(compilation).succeeded();
  }

  @Test
  @DisplayName("should compile successfully when processing sample8")
  void shouldCompileSuccessfullyWhenProcessingSample8() {
    // When
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/Sample8.java"));

    // Then
    assertThat(compilation).succeeded();
  }

  @Test
  @DisplayName("should preserve explicit path when user sets path")
  void shouldPreserveExplicitPathWhenUserSetsPath() {
    // When
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/Sample9.java"));

    // Then
    assertThat(compilation).succeeded();
  }

  @Test
  @DisplayName("should preserve explicit method when user sets method")
  void shouldPreserveExplicitMethodWhenUserSetsMethod() throws Exception {
    // When: the user sets method explicitly, the processor must not
    // append the message method again (duplicate annotation attribute
    // does not compile); like explicit path, the explicit value wins.
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/ExplicitMethodSample.java"));

    // Then
    assertThat(compilation).succeeded();
    String classFile = "";
    for (javax.tools.JavaFileObject file : compilation.generatedFiles()) {
      if (file.getName().contains("ExplicitMethodSample.class")) {
        try (java.io.InputStream in = file.openInputStream()) {
          classFile = new String(in.readAllBytes(), java.nio.charset.StandardCharsets.UTF_8);
        }
      }
    }
    org.assertj.core.api.Assertions.assertThat(classFile).contains("POST").doesNotContain("GET");
  }

  @Test
  @DisplayName("should resolve message from superclass when inherited")
  void shouldResolveMessageFromSuperclassWhenInherited() throws Exception {
    // When
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/Sample10.java"));

    // Then: compiling is not enough — an empty @RequestMapping also
    // compiles. The inherited WEBPB_METHOD/WEBPB_PATH constants must
    // actually land in the generated annotation (class-file constants).
    assertThat(compilation).succeeded();
    String classFile = "";
    for (javax.tools.JavaFileObject file : compilation.generatedFiles()) {
      if (file.getName().contains("Sample10.class")) {
        try (java.io.InputStream in = file.openInputStream()) {
          classFile = new String(in.readAllBytes(), java.nio.charset.StandardCharsets.UTF_8);
        }
      }
    }
    org.assertj.core.api.Assertions.assertThat(classFile).contains("/foo").contains("GET");
  }

  @Test
  @DisplayName("should compile when message method is lowercase")
  void shouldCompileWhenMessageMethodIsLowercase() {
    // When: RequestMethod only has uppercase constants, so a
    // hand-written WEBPB_METHOD = "get" must be uppercased.
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/Sample11.java"));

    // Then
    assertThat(compilation).succeeded();
  }

  @Test
  @DisplayName("should fail with a clear error when message method has no RequestMethod constant")
  void shouldFailWhenMessageMethodIsUnknown() {
    // When: splicing BREW into RequestMethod.BREW would emit code
    // that does not compile, with no hint about the real problem.
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/Sample12.java"));

    // Then
    assertThat(compilation).failed();
    org.assertj.core.api.Assertions.assertThat(compilation.errors().toString())
        .contains("Unknown HTTP method");
  }

  @Test
  @DisplayName("should compile when message method is empty and enrich path")
  void shouldCompileWhenMessageMethodIsEmptyAndEnrichPath() throws Exception {
    // When: generators emit WEBPB_METHOD = "" when the proto message
    // sets no method; the processor treated "" as an unknown method
    // and failed compilation instead of enriching just the path.
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/NoMethodSample.java"));

    // Then: compiles, and the path from the message lands in the
    // generated @RequestMapping (class-file constants).
    assertThat(compilation).succeeded();
    String classFile = "";
    for (javax.tools.JavaFileObject file : compilation.generatedFiles()) {
      if (file.getName().contains("NoMethodSample.class")) {
        try (java.io.InputStream in = file.openInputStream()) {
          classFile = new String(in.readAllBytes(), java.nio.charset.StandardCharsets.UTF_8);
        }
      }
    }
    org.assertj.core.api.Assertions.assertThat(classFile).contains("/nomethod");
  }

  @Test
  @DisplayName("should omit path when message path is empty")
  void shouldOmitPathWhenMessagePathIsEmpty() throws Exception {
    // When: generators emit WEBPB_PATH = "" when the proto message sets
    // no path; splicing path="" into @RequestMapping matches only the
    // empty path in Spring, dead-ending the handler. Empty is unset:
    // the path argument must be omitted (method still enriched).
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/NoPathSample.java"));

    // Then: load the generated class and inspect the annotation.
    assertThat(compilation).succeeded();
    byte[] classBytes = null;
    for (javax.tools.JavaFileObject file : compilation.generatedFiles()) {
      if (file.getName().contains("NoPathSample.class")) {
        try (java.io.InputStream in = file.openInputStream()) {
          classBytes = in.readAllBytes();
        }
      }
    }
    org.assertj.core.api.Assertions.assertThat(classBytes).isNotNull();
    Class<?> clazz = BytesClassLoader.define(classBytes);
    org.springframework.web.bind.annotation.RequestMapping mapping =
        clazz
            .getDeclaredMethod("sample", NoPathRequestClass())
            .getAnnotation(org.springframework.web.bind.annotation.RequestMapping.class);
    org.assertj.core.api.Assertions.assertThat(mapping).isNotNull();
    org.assertj.core.api.Assertions.assertThat(mapping.path()).isEmpty();
    org.assertj.core.api.Assertions.assertThat(mapping.method())
        .containsExactly(org.springframework.web.bind.annotation.RequestMethod.GET);
  }

  private static Class<?> NoPathRequestClass() throws ClassNotFoundException {
    return Class.forName("io.github.jinganix.webpb.processor.model.NoPathRequest");
  }

  private static final class BytesClassLoader extends ClassLoader {
    BytesClassLoader() {
      super(WebpbRequestMappingProcessorTest.class.getClassLoader());
    }

    static Class<?> define(byte[] bytes) {
      return new BytesClassLoader().defineClass("NoPathSample", bytes, 0, bytes.length);
    }
  }

  @Test
  @DisplayName("should fail compilation when processing invalid sample")
  void shouldFailCompilationWhenProcessingInvalidSample() {
    // When
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/SampleFailed1.java"));

    // Then
    assertThat(compilation).failed();
  }

  @Test
  @DisplayName("should fail compilation when value and path conflict")
  void shouldFailCompilationWhenValueAndPathConflict() {
    // When
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/SampleFailed2.java"));

    // Then
    assertThat(compilation).failed();
  }

  @Test
  @DisplayName("should fail compilation when ambiguous messages")
  void shouldFailCompilationWhenAmbiguousMessages() {
    // When
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/SampleFailed3.java"));

    // Then
    assertThat(compilation).failed();
  }

  @Test
  @DisplayName("should throw when init is called without required services")
  void shouldThrowWhenInitIsCalledWithoutRequiredServices() {
    // Given
    WebpbRequestMappingProcessor processor = new WebpbRequestMappingProcessor();
    ProcessingEnvironment env = mock(ProcessingEnvironment.class);
    Messager messager = mock(Messager.class);
    when(env.getMessager()).thenReturn(messager);

    // When / Then
    assertThatThrownBy(() -> processor.init(env)).isInstanceOf(RuntimeException.class);
  }

  private static String classFileContents(Compilation compilation, String marker) throws Exception {
    String classFile = "";
    for (javax.tools.JavaFileObject file : compilation.generatedFiles()) {
      if (file.getName().contains(marker)) {
        try (java.io.InputStream in = file.openInputStream()) {
          classFile = new String(in.readAllBytes(), java.nio.charset.StandardCharsets.UTF_8);
        }
      }
    }
    return classFile;
  }

  @Test
  @DisplayName("should enrich path from interface-inherited constant")
  void shouldEnrichPathFromInterfaceInheritedConstant() throws Exception {
    // When: the message declares no WEBPB_PATH itself; the constant
    // lives on an inherited interface (diamond via two holders).
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/InterfaceConstSample.java"));

    // Then
    assertThat(compilation).succeeded();
    org.assertj.core.api.Assertions.assertThat(
            classFileContents(compilation, "InterfaceConstSample.class"))
        .contains("/iface");
  }

  @Test
  @DisplayName("should prefer superclass constants over interface constants")
  void shouldPreferSuperclassConstantsOverInterfaceConstants() throws Exception {
    // When: a subclass of a generated message also implements an
    // interface declaring WEBPB_METHOD/WEBPB_PATH. webpbMeta() reads the
    // parent's constants, so the enriched mapping must use them too.
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/SuperclassConstantSample.java"));

    // Then
    assertThat(compilation).succeeded();
    String mapping = classFileContents(compilation, "SuperclassConstantSample.class");
    org.assertj.core.api.Assertions.assertThat(mapping).contains("/parent-route", "GET");
    org.assertj.core.api.Assertions.assertThat(mapping).doesNotContain("/interface-route", "POST");
  }

  @Test
  @DisplayName("should transform mappings in nested controller classes")
  void shouldTransformMappingsInNestedControllerClasses() throws Exception {
    // When: the annotated method lives in a nested class.
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/NestedControllerSample.java"));

    // Then: the nested class file carries the enriched /foo path.
    assertThat(compilation).succeeded();
    org.assertj.core.api.Assertions.assertThat(
            classFileContents(compilation, "NestedControllerSample$Inner"))
        .contains("/foo");
  }

  @Test
  @DisplayName("should resolve messages among mixed parameter types")
  void shouldResolveMessagesAmongMixedParameterTypes() throws Exception {
    // When: extra non-message parameters are present, a message is
    // detected only through a sub-interface of WebpbMessage, and a
    // parameter is typed as WebpbMessage itself.
    Compilation compilation =
        javac()
            .withProcessors(new WebpbRequestMappingProcessor())
            .compile(forResource("request/MixedParamsSample.java"));

    // Then
    assertThat(compilation).succeeded();
    org.assertj.core.api.Assertions.assertThat(
            classFileContents(compilation, "MixedParamsSample.class"))
        .contains("/foo")
        .contains("/inherited-iface");
  }
}
