@core @media
Feature: Media upload (journey 03:00)

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: A large photo is compressed to the size standard
    When I upload a 4000x3000 photo of about 8 MB
    Then the stored image is smaller than 900 KB
    And its longest side is at most 1600 px
    And thumbnails of 400 and 800 px exist

  @perf
  Scenario: A large photo is processed within the time standard
    When I upload a 4000x3000 photo of about 8 MB
    Then processing took less than 3 seconds

  Scenario: Uploading the same photo twice stores it once
    When I upload a 1200x900 photo
    And I upload the same photo again
    Then both uploads return the same media id

  Scenario: Files that are not images are refused
    When I upload a text file named "evil.jpg"
    Then the response status is 415

  Scenario: Visitors cannot upload
    When a visitor uploads a 1200x900 photo
    Then the response status is 401
