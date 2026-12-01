import org.jetbrains.kotlin.gradle.dsl.JvmTarget
import org.jetbrains.kotlin.konan.properties.Properties
import java.io.FileInputStream

plugins {
  `kotlin-dsl`
  `maven-publish`
}

val javaVersion = JavaVersion.VERSION_21

java {
  sourceCompatibility = javaVersion
  targetCompatibility = javaVersion
}

tasks.compileKotlin {
  compilerOptions {
    jvmTarget.set(JvmTarget.fromTarget(javaVersion.toString()))
  }
}

repositories {
  gradlePluginPortal()
  mavenCentral()
}

val properties = Properties()
FileInputStream(file("../gradle.properties")).use(properties::load)

for (key in properties.stringPropertyNames()) {
  ext.set(key, properties.getProperty(key))
}

val versionDependencyManagementPlugin: String = project.property("versionDependencyManagementPlugin") as String
val versionGoogleJavaFormat: String = project.property("versionGoogleJavaFormat") as String
val versionGradleMavenPublishPlugin: String = project.property("versionGradleMavenPublishPlugin") as String
val versionGradleVersionsPlugin: String = project.property("versionGradleVersionsPlugin") as String
val versionJacoco: String = project.property("versionJacoco") as String
val versionProtobufGradlePlugin: String = project.property("versionProtobufGradlePlugin") as String
val versionSpotlessPluginGradle: String = project.property("versionSpotlessPluginGradle") as String
val versionSpringBootGradlePlugin: String = project.property("versionSpringBootGradlePlugin") as String

dependencies {
  implementation("com.diffplug.spotless:spotless-plugin-gradle:${versionSpotlessPluginGradle}")
  implementation("com.github.ben-manes:gradle-versions-plugin:${versionGradleVersionsPlugin}")
  implementation("com.google.googlejavaformat:google-java-format:${versionGoogleJavaFormat}")
  implementation("com.google.protobuf:protobuf-gradle-plugin:${versionProtobufGradlePlugin}")
  implementation("com.vanniktech:gradle-maven-publish-plugin:${versionGradleMavenPublishPlugin}")
  implementation("io.spring.gradle:dependency-management-plugin:${versionDependencyManagementPlugin}")
  implementation("org.jacoco:org.jacoco.agent:${versionJacoco}")
  implementation("org.jacoco:org.jacoco.ant:${versionJacoco}")
  implementation("org.springframework.boot:spring-boot-gradle-plugin:${versionSpringBootGradlePlugin}")
  implementation(kotlin("script-runtime"))
}
