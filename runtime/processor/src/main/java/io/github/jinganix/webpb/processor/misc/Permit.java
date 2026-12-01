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

package io.github.jinganix.webpb.processor.misc;

import java.lang.reflect.AccessibleObject;
import java.lang.reflect.Method;

/** Utility to grant reflection permit. */
public class Permit {

  private Permit() {}

  private static <T extends AccessibleObject> T setAccessible(T accessor) {
    accessor.setAccessible(true);
    return accessor;
  }

  /**
   * Return a method by reflection.
   *
   * @param c target class type
   * @param moduleName module name
   * @param parameterTypes type array of the method
   * @return the Method object
   * @throws NoSuchMethodException if method not found
   */
  public static Method getMethod(Class<?> c, String moduleName, Class<?>... parameterTypes)
      throws NoSuchMethodException {
    Method m = null;
    Class<?> oc = c;
    while (c != null) {
      try {
        m = c.getDeclaredMethod(moduleName, parameterTypes);
        break;
      } catch (NoSuchMethodException ignored) {
        // ignored
      }
      c = c.getSuperclass();
    }

    if (m == null) {
      throw new NoSuchMethodException(
          oc == null ? "" : oc.getName() + " :: " + moduleName + "(args)");
    }
    return setAccessible(m);
  }
}
