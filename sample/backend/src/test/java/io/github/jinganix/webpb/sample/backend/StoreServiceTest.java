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

package io.github.jinganix.webpb.sample.backend;

import static org.assertj.core.api.Assertions.assertThat;

import io.github.jinganix.webpb.sample.proto.common.PageablePb;
import io.github.jinganix.webpb.sample.proto.store.StoreListRequest;
import io.github.jinganix.webpb.sample.proto.store.StoreListResponse;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

@DisplayName("StoreService")
class StoreServiceTest {

  private final StoreService service = new StoreService();

  @Test
  @DisplayName("should report paging consistent with the returned stores")
  void shouldReportPagingConsistentWithReturnedStores() {
    for (int attempt = 0; attempt < 50; attempt++) {
      StoreListResponse response =
          service.getStores(new StoreListRequest(new PageablePb(true, 30, 10, "")));
      int totalCount = response.getPaging().getTotalCount();
      assertThat(response.getStores())
          .allSatisfy(store -> assertThat(store.getId()).isLessThan((long) totalCount));
    }
  }

  @Test
  @DisplayName("should not divide by zero or emit negative pages for zero size and page")
  void shouldNotDivideByZeroOrEmitNegativePagesForZeroSizeAndPage() {
    // When / Then: size=0 used to throw ArithmeticException in
    // (totalCount + size - 1) / size; page=0 produced negative ids.
    StoreListResponse response =
        service.getStores(new StoreListRequest(new PageablePb(true, 0, 0, "")));
    assertThat(response.getPaging().getSize()).isGreaterThanOrEqualTo(1);
    assertThat(response.getPaging().getPage()).isGreaterThanOrEqualTo(1);
    assertThat(response.getStores())
        .allSatisfy(store -> assertThat(store.getId()).isGreaterThanOrEqualTo(0L));
  }

  @Test
  @DisplayName("should not overflow totalPage for maximum size")
  void shouldNotOverflowTotalPageForMaximumSize() {
    // size = Integer.MAX_VALUE overflowed (totalCount + size - 1) in
    // int arithmetic, producing a negative totalPage and a store loop
    // over billions of negative ids.
    StoreListResponse response =
        service.getStores(new StoreListRequest(new PageablePb(true, Integer.MAX_VALUE, 1, "")));
    assertThat(response.getPaging().getTotalPage()).isGreaterThanOrEqualTo(1);
    assertThat(response.getStores())
        .allSatisfy(store ->
            assertThat(store.getId())
                .isGreaterThanOrEqualTo(0L)
                .isLessThan((long) response.getPaging().getTotalCount()));
  }
}
