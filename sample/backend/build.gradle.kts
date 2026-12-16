import utils.Vers.versionJacksonAnnotations
import utils.Vers.versionJupiter
import utils.Vers.versionLombok
import utils.hierarchicalGroup

plugins {
  id("com.google.protobuf")
  id("io.github.jinganix.webpb.java")
  id("io.spring.dependency-management")
  id("java.common")
  id("org.springframework.boot")
  idea
}

group = hierarchicalGroup()

dependencies {
  annotationProcessor("org.projectlombok:lombok:${versionLombok}")
  annotationProcessor(project(":runtime:processor"))
  compileOnly("org.projectlombok:lombok:${versionLombok}")
  implementation("com.fasterxml.jackson.core:jackson-annotations:${versionJacksonAnnotations}")
  implementation("org.springframework.boot:spring-boot-starter-validation")
  implementation("org.springframework.boot:spring-boot-starter-web")
  implementation(project(":runtime:java"))
  protobuf(project(":sample:proto"))
  testAnnotationProcessor("org.projectlombok:lombok:${versionLombok}")
  testAnnotationProcessor(project(":runtime:processor"))
  testCompileOnly("org.projectlombok:lombok:${versionLombok}")
  testImplementation("org.springframework.boot:spring-boot-starter-test")
  testImplementation("org.springframework.boot:spring-boot-starter-web")
  testImplementation("org.springframework.boot:spring-boot-starter-webmvc-test")
  testRuntimeOnly("org.junit.platform:junit-platform-launcher:${versionJupiter}")
}

tasks.test {
  useJUnitPlatform()
}

tasks.bootJar {
  enabled = false
}

tasks.generateProto {
  dependsOn(":plugin:buildGoJava")
}

val generatedMain = layout.buildDirectory.dir("generated/sources/src/main").get()
sourceSets {
  main {
    java {
      srcDir(generatedMain)
    }
  }
  test {
    java {
      srcDir(generatedMain)
    }
  }
}
